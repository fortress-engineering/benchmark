package projects_test

import (
	"bytes"
	"maps"
	"network/group/projects"
	"network/wire"
	"testing"
)

type command = wire.Command
type history struct {
	t      *testing.T
	handle wire.Handler
	state  []byte
	peer   wire.Call
}

func (h *history) want(c command, code string, rows ...map[string]string) {
	h.t.Helper()
	var expected map[string]string
	if len(rows) > 0 {
		expected = rows[0]
	}
	prior := bytes.Clone(h.state)
	calls := 0
	next, r := h.handle(h.state, c, func(service string, q command) wire.Result {
		calls++
		if calls > 1 || h.peer == nil {
			h.t.Fatalf("unexpected peer %s %+v", service, q)
		}
		return h.peer(service, q)
	})
	if r.Code != code || (r.Rows == nil) != (expected == nil) || !maps.Equal(r.Rows, expected) {
		h.t.Fatalf("%+v got %+v want %s %v", c, r, code, expected)
	}
	if (code != "ok" || expected != nil) && !bytes.Equal(prior, next) {
		h.t.Fatalf("%+v modified state", c)
	}
	h.state = next
}

func (h *history) ok(cs ...command) {
	h.t.Helper()
	for _, c := range cs {
		h.want(c, "ok")
	}
}

func (h *history) read(op, id, want string) {
	h.t.Helper()
	h.want(command{Op: op, ID: id}, "ok", map[string]string{id: want})
}

func unit(service string, c command) wire.Result {
	if service != "charter" || c != (command{Op: "unit", ID: "U"}) {
		return wire.Result{Code: "unknown"}
	}
	return wire.Result{Code: "ok", Rows: map[string]string{"U": "C:S:900:active"}}
}

// A signature can have taken effect despite a lost reply. Replaying
// identical terms must reach the peer, even if a changed request failed.
func lostSignature(t *testing.T, expected command) wire.Call {
	phase := 0
	return func(service string, c command) wire.Result {
		if service != "charter" {
			t.Fatal(service)
		}
		if c != expected {
			if phase != 1 {
				t.Fatalf("unexpected signature %+v", c)
			}
			return wire.Result{Code: "disputed"}
		}
		phase++
		switch phase {
		case 1:
			return wire.Result{Code: "lost"}
		case 2:
			return wire.Result{Code: "ok"}
		default:
			t.Fatal("signature repeated after acknowledgment")
			return wire.Result{}
		}
	}
}

func TestCriticalPathAndCycle(t *testing.T) {
	h := history{t: t, handle: projects.Project, peer: unit}
	h.ok(command{Op: "charter", ID: "P", Site: "U", Actor: "M", Amount: 700, Day: 7})
	h.want(command{Op: "plan", ID: "P", Day: 1}, "ok", map[string]string{})
	h.want(command{Op: "freeze", ID: "P", Day: 1}, "empty")
	for id, d := range map[string]int{"A": 2, "B": 1, "C": 3, "D": 2} {
		h.ok(command{Op: "task", ID: id, Ref: "P", Kind: "labor", Amount: 100, Units: d})
	}
	h.ok(command{Op: "precede", ID: "B", Ref: "A"}, command{Op: "precede", ID: "C", Ref: "A"},
		command{Op: "precede", ID: "D", Ref: "B"}, command{Op: "precede", ID: "D", Ref: "C"})
	h.want(command{Op: "precede", ID: "A", Ref: "D"}, "cycle")
	h.want(command{Op: "precede", ID: "C", Ref: "C"}, "cycle")
	h.want(command{Op: "precede", ID: "C", Ref: "A"}, "duplicate")
	h.want(command{Op: "plan", ID: "P", Day: 2}, "ok", map[string]string{"A": "2:3:1:-1", "B": "4:4:5:1", "C": "4:6:3:-1", "D": "7:8:6:-1"})
	h.want(command{Op: "freeze", ID: "P", Day: 2}, "late")
	h.ok(command{Op: "detach", ID: "D", Ref: "C"}, command{Op: "freeze", ID: "P", Day: 2})
	h.want(command{Op: "baseline", ID: "P"}, "ok", map[string]string{"A": "2:3:3:1", "B": "4:4:5:1", "C": "4:6:5:1", "D": "5:6:6:1"})
}

func TestDeliverySurvivesLateAcceptanceAndLostSignature(t *testing.T) {
	h := history{t: t, handle: projects.Project, peer: unit}
	h.ok(command{Op: "charter", ID: "P", Site: "U", Actor: "M", Amount: 300, Day: 10},
		command{Op: "task", ID: "A", Ref: "P", Kind: "labor", Amount: 100, Units: 1},
		command{Op: "task", ID: "B", Ref: "P", Kind: "materials", Amount: 100, Units: 5},
		command{Op: "precede", ID: "B", Ref: "A"}, command{Op: "freeze", ID: "P", Day: 1})
	h.peer = lostSignature(t, command{Op: "sign", ID: "P", Actor: "S", Ref: "W", Key: "project", Site: "U", Kind: "procure", Amount: 200})
	release := command{Op: "release", ID: "P", Ref: "W", Actor: "S"}
	h.want(release, "deferred")
	h.read("project", "P", "U:C:M:300:10:scheduled:200")
	h.want(command{Op: "release", ID: "P", Ref: "X", Actor: "S"}, "disputed")
	h.ok(release)
	h.want(release, "conflict")
	h.ok(command{Op: "start", ID: "A", Actor: "L"},
		command{Op: "change", ID: "V", Ref: "A", Actor: "M", Amount: 21},
		command{Op: "change", ID: "X", Ref: "A", Actor: "M", Amount: 4},
		command{Op: "decide", ID: "V", Actor: "S", Kind: "accept"})
	h.want(command{Op: "decide", ID: "X", Actor: "S", Kind: "accept"}, "stale")
	h.peer = func(service string, c command) wire.Result {
		if c.ID != "K" {
			t.Fatal(c)
		}
		if service == "roster" && c.Op == "record" {
			return wire.Result{Code: "ok", Rows: map[string]string{"K": "W:O:U:C:I:7:15:15:8:10001000"}}
		}
		t.Fatal(service, c)
		return wire.Result{}
	}
	h.ok(command{Op: "post", ID: "N", Ref: "A", Key: "K"})
	h.peer = nil
	h.want(command{Op: "post", ID: "R", Ref: "A", Key: "K"}, "duplicate")
	start := command{Op: "start", ID: "B", Actor: "L"}
	h.want(start, "early")
	h.ok(command{Op: "advance", Day: 3}, command{Op: "update", ID: "A", Actor: "L", Units: 100},
		command{Op: "check", ID: "A", Actor: "I", Kind: "rework"})
	h.read("report", "P", "100:60:120:-40:-60")
	h.ok(command{Op: "update", ID: "A", Actor: "L", Units: 100}, command{Op: "check", ID: "A", Actor: "I", Kind: "pass"})
	h.want(start, "blocked")
	h.ok(command{Op: "advance", Day: 4}, start)
	h.peer = func(service string, c command) wire.Result {
		if service != "plant" || c != (command{Op: "entry", ID: "K"}) {
			t.Fatal(service, c)
		}
		return wire.Result{Code: "ok", Rows: map[string]string{"K": "J:1:Q:4:2:40:6"}}
	}
	h.ok(command{Op: "post", ID: "R", Ref: "B", Key: "K"}, command{Op: "update", ID: "B", Actor: "L", Units: 100},
		command{Op: "check", ID: "B", Actor: "I", Kind: "pass"})
	h.want(command{Op: "close", ID: "P"}, "pending")
	h.ok(command{Op: "decide", ID: "X", Actor: "S", Kind: "deny"}, command{Op: "close", ID: "P"}, command{Op: "archive", ID: "P"}, command{Op: "advance", Day: 50})
	h.read("report", "P", "100:221:166:121:55")
	h.read("certificate", "P", "C:U:1:4:300:166:M")
	h.want(command{Op: "certificate", ID: "P", Version: 1}, "ok", map[string]string{"P": "C:U:1:4:300:166"})
}

func TestCapitalEstimatesAndReversals(t *testing.T) {
	h := history{t: t, handle: projects.Assets, peer: func(service string, c command) wire.Result {
		if service != "project" || c != (command{Op: "certificate", ID: "P"}) {
			t.Fatal(service, c)
		}
		return wire.Result{Code: "ok", Rows: map[string]string{"P": "C:U:1:4:300:104:M"}}
	}}
	h.ok(command{Op: "acquire", ID: "A", Ref: "P", Actor: "K"},
		command{Op: "component", ID: "Z", Ref: "A", Amount: 104, Units: 2}, command{Op: "remove", ID: "Z"},
		command{Op: "component", ID: "B", Ref: "A", Amount: 104, Tax: 3, Units: 3})
	h.peer = lostSignature(t, command{Op: "sign", ID: "A", Actor: "S", Ref: "W", Key: "assets", Site: "U", Kind: "procure", Amount: 104})
	activate := command{Op: "activate", ID: "A", Key: "W", Actor: "S"}
	h.want(activate, "deferred")
	h.read("part", "B", "A:104:3:3:staged:0:0:0:0")
	h.ok(activate)
	h.want(command{Op: "schedule", ID: "B"}, "ok", map[string]string{"1": "33", "2": "34", "3": "34"})
	charge := command{Op: "charge", ID: "B"}
	h.ok(charge)
	h.want(command{Op: "assess", ID: "R", Ref: "B"}, "posted")
	h.ok(command{Op: "close", ID: "S1"})
	h.read("statement", "S1", "1:104:33:0:71:0")
	h.ok(command{Op: "assess", ID: "R", Ref: "B", Amount: 50, Units: 2, Actor: "K"})
	h.want(charge, "pending")
	h.want(command{Op: "close", ID: "S2"}, "pending")
	h.ok(command{Op: "decide", ID: "R", Actor: "S", Kind: "approve"})
	h.read("assessment", "R", "B:2:50:2:approved:21")
	h.want(command{Op: "schedule", ID: "B"}, "ok", map[string]string{"2": "23", "3": "24"})
	h.ok(charge, command{Op: "close", ID: "S2"}, charge)
	h.read("statement", "S2", "2:104:23:21:27:0")
	h.read("part", "B", "A:104:3:3:mature:3:3:80:21")
	h.want(command{Op: "schedule", ID: "B"}, "ok", map[string]string{})
	h.ok(command{Op: "undo", ID: "B", Actor: "K"})
	h.want(command{Op: "detail", ID: "B", Day: 3}, "missing")
	h.want(command{Op: "part", ID: "B", Version: 1}, "ok", map[string]string{"B": "A:104:3:3:service:27:2"})
	h.ok(charge)
	h.want(command{Op: "detail", ID: "B", Day: 3}, "ok", map[string]string{"B": "27:24:3"})
	h.ok(command{Op: "close", ID: "S3"}, command{Op: "dispose", ID: "B", Actor: "S", Amount: 1}, command{Op: "close", ID: "S4"})
	h.read("statement", "S3", "3:104:24:0:3:0")
	h.read("statement", "S4", "4:0:0:0:0:-2")
	h.read("register", "A", "P:C:U:104:K:retired:1")
	h.read("statement", "S1", "1:104:33:0:71:0")
}
