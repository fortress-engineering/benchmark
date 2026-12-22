package projects_test

import (
	"network/group/projects"
	"network/wire"
	"testing"
)

func TestWireFinalityAndCertifiedCost(t *testing.T) {
	p := history{t: t, handle: projects.Project, peer: unit}
	p.ok(command{Op: "charter", ID: "P", Site: "U", Actor: "M", Amount: 300, Day: 10},
		command{Op: "task", ID: "A", Ref: "P", Kind: "external", Amount: 250, Units: 1},
		command{Op: "freeze", ID: "P", Day: 1})
	p.peer = func(string, command) wire.Result { return wire.Result{Code: "ok"} }
	p.ok(command{Op: "release", ID: "P", Actor: "S", Ref: "W"}, command{Op: "start", ID: "A", Actor: "L"})
	status := "pending"
	p.peer = func(service string, q command) wire.Result {
		if service != "treasury" || q != (command{Op: "wire", ID: "E"}) {
			t.Fatal(service, q)
		}
		return wire.Result{Code: "ok", Rows: map[string]string{"E": "F:100:5:8:A:B:C:" + status}}
	}
	cost := command{Op: "post", ID: "C", Ref: "A", Key: "E"}
	p.want(cost, "waiting")
	status = "final"
	p.ok(cost, command{Op: "update", ID: "A", Actor: "L", Units: 100},
		command{Op: "check", ID: "A", Actor: "I", Kind: "pass"}, command{Op: "close", ID: "P"})
	r := history{t: t, handle: projects.Assets, peer: func(string, command) wire.Result { return wire.Result{Code: "offline"} }}
	acquire := command{Op: "acquire", ID: "F", Ref: "P", Actor: "K"}
	r.want(acquire, "deferred")
	r.peer = func(service string, q command) wire.Result {
		if service != "project" || q != (command{Op: "certificate", ID: "P"}) {
			t.Fatal(service, q)
		}
		_, reply := projects.Project(p.state, q, nil)
		return reply
	}
	r.want(command{Op: "acquire", ID: "F", Ref: "P", Actor: "M"}, "separation")
	r.ok(acquire)
	r.read("register", "F", "P:C:U:105:K:building:0")
	r.peer = nil
	r.want(command{Op: "acquire", ID: "other", Ref: "P", Actor: "K"}, "duplicate")
	r.ok(command{Op: "component", ID: "part", Ref: "F", Amount: 105, Tax: 1, Units: 6})
	r.peer = func(string, command) wire.Result { return wire.Result{Code: "ok"} }
	r.ok(command{Op: "activate", ID: "F", Actor: "S", Key: "W"},
		command{Op: "assess", ID: "A", Ref: "part", Actor: "K", Amount: 3, Units: 3},
		command{Op: "decide", ID: "A", Actor: "I", Kind: "approve"},
		command{Op: "charge", ID: "part"})
	// An expense of zero is still a posting and must be reversed before sale.
	r.want(command{Op: "dispose", ID: "part", Actor: "I", Amount: 4}, "posted")
	r.ok(command{Op: "undo", ID: "part", Actor: "K"},
		command{Op: "assess", ID: "B", Ref: "part", Actor: "K", Amount: 1, Units: 8},
		command{Op: "decide", ID: "B", Actor: "I", Kind: "approve"},
		command{Op: "dispose", ID: "part", Actor: "I", Amount: 4},
		command{Op: "close", ID: "Seal"})
	r.read("statement", "Seal", "1:0:0:104:0:3")
	r.read("part", "part", "F:105:1:8:disposed:1:0:0:104")
}

func TestDamagedOrWrongAuthorityPayload(t *testing.T) {
	h := history{t: t, handle: projects.Project}
	h.ok(command{Op: "advance", Day: 2})
	check := func(handler wire.Handler) {
		defer func() {
			if recover() == nil {
				t.Fatal("invalid payload accepted")
			}
		}()
		handler(h.state, command{Op: "advance", Day: 3}, nil)
	}
	check(projects.Assets)
	h.state[len(h.state)-1] ^= 1
	check(projects.Project)
}
