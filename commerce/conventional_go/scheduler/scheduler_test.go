package scheduler

import (
	"bytes"
	"strconv"
	"testing"

	"network/wire"
)

type command = wire.Command

type scenario struct {
	t     *testing.T
	state []byte
}

func (s *scenario) step(c command, code string, peer ...string) map[string]string {
	s.t.Helper()
	before := bytes.Clone(s.state)
	called := false
	state, reply := Handle(s.state, c, func(service string, q command) wire.Result {
		if called || len(peer) == 0 || service != "merchant" || q != (command{Op: "send", ID: "P:Bill"}) {
			s.t.Fatalf("unexpected call %s %+v", service, q)
		}
		called = true
		return result(peer[0])
	})
	if called != (len(peer) > 0) || reply.Code != code {
		s.t.Fatalf("%+v got %+v, called=%v, want %s with peer %v", c, reply, called, code, peer)
	}
	if (code != "ok" || reply.Rows != nil) && !bytes.Equal(state, before) {
		s.t.Fatalf("%+v changed state", c)
	}
	s.state = state
	return reply.Rows
}

func (s *scenario) ok(cs ...command) {
	s.t.Helper()
	for _, c := range cs {
		if s.step(c, "ok") != nil {
			s.t.Fatalf("%+v returned rows", c)
		}
	}
}

func (s *scenario) read(c command, want string) {
	s.t.Helper()
	rows := s.step(c, "ok")
	if len(rows) != 1 || rows[c.ID] != want {
		s.t.Fatalf("%+v got %v, want %s", c, rows, want)
	}
}

func draft(t *testing.T) *scenario {
	s := &scenario{t: t}
	s.ok(command{Op: "lane", ID: "L", Units: 1, Day: 2, Amount: 2, Tax: 10},
		command{Op: "run", ID: "R", Ref: "L", Actor: "Owner"},
		command{Op: "register", ID: "W", Ref: "L", Kind: "all", Day: 3},
		command{Op: "register", ID: "B", Ref: "L", Kind: "payment", Day: 99},
		command{Op: "task", ID: "Z", Ref: "R", Kind: "payment", Key: "P:Bill", Amount: 10, Day: 1})
	return s
}

func TestExpiredLeaseAndLostDelivery(t *testing.T) {
	s := draft(t)
	s.ok(command{Op: "publish", ID: "R", Actor: "Owner"},
		command{Op: "claim", ID: "Old", Ref: "Z", Actor: "W"},
		command{Op: "pause", ID: "L"}, command{Op: "renew", ID: "Old", Actor: "W"},
		command{Op: "advance", Day: 3})
	s.read(command{Op: "lease", ID: "Old"}, "Z:W:1:3:1:active:0")
	s.step(command{Op: "renew", ID: "Old", Actor: "W"}, "limit")
	s.step(command{Op: "reap", ID: "Old"}, "early")
	deliver := command{Op: "deliver", ID: "Old", Actor: "W"}
	s.step(deliver, "deferred", "offline")
	s.step(deliver, "waiting", "waiting")
	s.step(deliver, "deferred", "lost")
	s.ok(command{Op: "resume", ID: "L"}, command{Op: "advance", Day: 5})
	s.step(deliver, "expired")
	s.step(command{Op: "next", ID: "B"}, "capacity")
	s.step(command{Op: "cancel", ID: "R", Actor: "Owner"}, "busy")
	s.ok(command{Op: "snapshot", ID: "First", Ref: "L"}, command{Op: "reap", ID: "Old"})
	s.read(command{Op: "job", ID: "Z"}, "R:payment:P~Bill:waiting:6:1:0:-")
	s.step(command{Op: "next", ID: "B"}, "empty")
	s.ok(command{Op: "advance", Day: 6}, command{Op: "claim", ID: "New", Ref: "Z", Actor: "B"})
	s.step(deliver, "conflict")
	retry := command{Op: "deliver", ID: "New", Actor: "B"}
	s.step(retry, "ok", "ok")
	s.ok(command{Op: "suspend", ID: "B"}, command{Op: "advance", Day: 100}, retry,
		command{Op: "snapshot", ID: "Last", Ref: "L"})
	s.read(command{Op: "history", ID: "First"}, "L:5:1:1:0:0:0:0:0")
	s.read(command{Op: "history", ID: "Last"}, "L:100:2:0:1:0:1:6:0")
	s.read(command{Op: "history", ID: "Last", Version: 1}, "L:100:2:0:1:0:1")
	s.read(command{Op: "progress", ID: "R"}, "L:Owner:complete:0:0:0:1:0")
}

func TestPriorityAndRedrive(t *testing.T) {
	s := draft(t)
	s.ok(command{Op: "task", ID: "X", Ref: "R", Kind: "payment", Key: "X", Day: 1, Amount: 10},
		command{Op: "task", ID: "A", Ref: "R", Kind: "payment", Key: "A", Day: 4, Amount: 11},
		command{Op: "publish", ID: "R", Actor: "Owner"}, command{Op: "advance", Day: 4})
	s.read(command{Op: "next", ID: "B"}, "X:11:1")
	s.step(command{Op: "claim", ID: "One", Actor: "B", Ref: "Z"}, "priority")
	s.ok(command{Op: "claim", ID: "One", Actor: "B", Ref: "X"}, command{Op: "suspend", ID: "B"})
	fail := command{Op: "fail", ID: "One", Actor: "B", Kind: "transient"}
	s.step(fail, "forbidden")
	s.ok(command{Op: "reinstate", ID: "B"}, fail)
	s.read(command{Op: "next", ID: "B"}, "Z:11:1")
	s.ok(command{Op: "advance", Day: 5}, command{Op: "claim", ID: "Two", Actor: "B", Ref: "Z"},
		command{Op: "fail", ID: "Two", Actor: "B", Kind: "permanent"})
	s.read(command{Op: "job", ID: "Z"}, "R:payment:P~Bill:dead:1:1:0:-")
	for _, actor := range []string{"Owner", "B"} {
		s.step(command{Op: "redrive", ID: "Z", Actor: actor, Day: 5}, "forbidden")
	}
	s.ok(command{Op: "redrive", ID: "Z", Actor: "Admin", Day: 5})
	s.read(command{Op: "job", ID: "Z"}, "R:payment:P~Bill:waiting:5:0:1:-")
}

func TestDeepGraph(t *testing.T) {
	// Each task depends on the next two. Traversing every path separately
	// would be exponential, and the run starts with the deepest task.
	r := &run{Status: "draft"}
	s := scheduler{Runs: map[string]*run{"R": r}, Jobs: map[string]*job{}}
	for i := 0; i < 1000; i++ {
		id := strconv.Itoa(i)
		r.Jobs = append(r.Jobs, id)
		j := &job{Run: "R", Status: "waiting"}
		for p := i + 1; p <= i+2 && p < 1000; p++ {
			j.Requires = append(j.Requires, strconv.Itoa(p))
		}
		s.Jobs[id] = j
	}
	if code := s.editEdge(command{Op: "depend", ID: "999", Ref: "0"}).Code; code != "cycle" {
		t.Fatal(code)
	}
	rows := s.plan(r).Rows
	if len(rows) != 1000 || rows["0"] != "2:999:999:0" || rows["500"] != "2:499:499:500" || rows["999"] != "0:0:0:999" {
		t.Fatal(rows["0"], rows["500"], rows["999"])
	}
	if code := s.editEdge(command{Op: "detach", ID: "0", Ref: "2"}).Code; code != "ok" {
		t.Fatal(code)
	}
	impact := s.impact(r, "500").Rows
	if len(impact) != 500 || impact["0"] != "waiting:999:1" || impact["499"] != "waiting:500:2" {
		t.Fatal(len(impact), impact["0"], impact["499"])
	}
}
