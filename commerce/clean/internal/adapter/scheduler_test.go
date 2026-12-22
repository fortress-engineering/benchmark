package adapter

import (
	"bytes"
	"testing"

	"network/wire"
)

type commandSession struct {
	t       *testing.T
	handler wire.Handler
	state   []byte
	peer    wire.Call
}

func (s *commandSession) step(c wire.Command, want string) map[string]string {
	s.t.Helper()
	calls := 0
	next, r := s.handler(s.state, c, func(name string, cmd wire.Command) wire.Result {
		calls++
		if calls > 1 || s.peer == nil {
			s.t.Fatalf("unexpected call to %s %+v", name, cmd)
		}
		return s.peer(name, cmd)
	})
	if r.Code != want {
		s.t.Fatalf("%+v got %+v want %s", c, r, want)
	}
	if (want != "ok" || r.Rows != nil) && !bytes.Equal(next, s.state) {
		s.t.Fatalf("%+v unexpectedly changed state", c)
	}
	s.state = next
	return r.Rows
}

func (s *commandSession) apply(cmds ...wire.Command) {
	s.t.Helper()
	for _, c := range cmds {
		if rows := s.step(c, "ok"); rows != nil {
			s.t.Fatalf("mutation returned %v", rows)
		}
	}
}

func (s *commandSession) expect(op, id, want string) {
	s.t.Helper()
	got := s.step(wire.Command{Op: op, ID: id}, "ok")
	if len(got) != 1 || got[id] != want {
		s.t.Fatalf("%s %s: got %v want %s", op, id, got, want)
	}
}

func TestSchedulerElectionAndExpiry(t *testing.T) {
	s := commandSession{t: t, handler: Scheduler}
	s.apply(
		wire.Command{Op: "lane", ID: "L", Units: 1, Day: 2, Amount: 1, Tax: 3},
		wire.Command{Op: "run", ID: "R", Ref: "L", Actor: "owner"},
		wire.Command{Op: "task", ID: "B", Ref: "R", Kind: "payment", Key: "P:one", Day: 1, Amount: 5},
		wire.Command{Op: "task", ID: "A", Ref: "R", Kind: "payment", Key: "P:two", Day: 1, Amount: 5},
		wire.Command{Op: "task", ID: "0", Ref: "R", Kind: "payment", Key: "P:three", Day: 4, Amount: 6},
		wire.Command{Op: "publish", ID: "R", Actor: "owner"},
		wire.Command{Op: "register", ID: "w", Kind: "all", Ref: "L", Day: 20},
		wire.Command{Op: "register", ID: "v", Kind: "payment", Ref: "L", Day: 20},
		wire.Command{Op: "advance", Day: 4})
	s.expect("next", "w", "A:6:1")
	s.step(wire.Command{Op: "claim", ID: "x", Ref: "B", Actor: "w"}, "priority")
	s.apply(wire.Command{Op: "claim", ID: "x", Ref: "A", Actor: "w"},
		wire.Command{Op: "pause", ID: "L"},
		wire.Command{Op: "renew", ID: "x", Actor: "w"},
		wire.Command{Op: "resume", ID: "L"},
		wire.Command{Op: "advance", Day: 7})
	s.step(wire.Command{Op: "reap", ID: "x"}, "early")
	s.apply(wire.Command{Op: "advance", Day: 8})
	s.step(wire.Command{Op: "deliver", ID: "x", Actor: "w"}, "expired")
	s.step(wire.Command{Op: "next", ID: "w"}, "busy")
	s.step(wire.Command{Op: "next", ID: "v"}, "capacity")
	s.step(wire.Command{Op: "cancel", ID: "R", Actor: "owner"}, "busy")
	s.apply(wire.Command{Op: "reap", ID: "x"}, wire.Command{Op: "snapshot", ID: "H", Ref: "L"})
	s.expect("job", "A", "R:payment:P~two:dead:1:1:0:-")
	s.step(wire.Command{Op: "redrive", ID: "A", Actor: "w", Day: 8}, "forbidden")
	s.apply(wire.Command{Op: "redrive", ID: "A", Actor: "v", Day: 8})
	s.expect("history", "H", "L:8:1:0:1:0:0:5:1")
	s.expect("lease", "x", "A:w:4:7:1:expired:8")
	s.expect("job", "A", "R:payment:P~two:waiting:8:0:1:-")
}

func TestSchedulerLostPaymentAcknowledgement(t *testing.T) {
	s := commandSession{t: t, handler: Scheduler}
	s.apply(
		wire.Command{Op: "lane", ID: "L", Units: 1, Day: 2, Amount: 2, Tax: 1},
		wire.Command{Op: "run", ID: "R", Ref: "L", Actor: "owner"},
		wire.Command{Op: "task", ID: "A", Ref: "R", Kind: "payment", Key: "P:two", Day: 1, Amount: 5},
		wire.Command{Op: "publish", ID: "R", Actor: "owner"},
		wire.Command{Op: "register", ID: "w", Kind: "all", Ref: "L", Day: 20},
		wire.Command{Op: "claim", ID: "x", Ref: "A", Actor: "w"})
	calls := 0
	s.peer = func(name string, c wire.Command) wire.Result {
		if name != "merchant" || c != (wire.Command{Op: "send", ID: "P:two"}) {
			t.Fatal(name, c)
		}
		calls++
		if calls == 1 {
			return wire.Result{Code: "lost"}
		}
		return wire.Result{Code: "ok"}
	}
	deliver := wire.Command{Op: "deliver", ID: "x", Actor: "w"}
	s.step(deliver, "deferred")
	s.expect("lease", "x", "A:w:1:2:0:active:0")
	s.apply(deliver, wire.Command{Op: "suspend", ID: "w"}, wire.Command{Op: "advance", Day: 100}, deliver)
	if calls != 2 {
		t.Fatal(calls)
	}
	s.expect("progress", "R", "L:owner:complete:0:0:0:1:0")
}
