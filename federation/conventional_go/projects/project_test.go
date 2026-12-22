package projects_test

import (
	"testing"

	"network/group/projects"
	"network/wire"
)

func charter(t *testing.T, promise int) *history {
	t.Helper()
	h := &history{t: t, handler: projects.Project}
	h.peer(wire.Command{Op: "charter", ID: "P", Site: "U", Actor: "M", Amount: 500, Day: promise},
		"charter", wire.Command{Op: "unit", ID: "U"}, projection("U", "Co:Supervisor:800:active"), "ok")
	return h
}

func TestCriticalPath(t *testing.T) {
	h := charter(t, 6)
	h.run(wire.Command{Op: "plan", ID: "P", Day: 1}, nil, wire.Result{Code: "ok", Rows: map[string]string{}})
	for id, duration := range map[string]int{"A": 1, "B": 2, "C": 3, "D": 2} {
		h.ok(wire.Command{Op: "task", ID: id, Ref: "P", Kind: "labor", Units: duration, Amount: 100})
	}
	for _, edge := range [][2]string{{"B", "A"}, {"C", "A"}, {"D", "B"}, {"D", "C"}} {
		h.ok(wire.Command{Op: "precede", ID: edge[0], Ref: edge[1]})
	}
	h.expect(wire.Command{Op: "precede", ID: "A", Ref: "D"}, "cycle")
	h.expect(wire.Command{Op: "precede", ID: "A", Ref: "A"}, "cycle")
	h.expect(wire.Command{Op: "precede", ID: "D", Ref: "B"}, "duplicate")
	h.expect(wire.Command{Op: "freeze", ID: "P", Day: 2}, "late")
	h.ok(wire.Command{Op: "detach", ID: "D", Ref: "C"})
	h.expect(wire.Command{Op: "detach", ID: "D", Ref: "C"}, "missing")
	h.ok(wire.Command{Op: "precede", ID: "D", Ref: "C"})
	plan := wire.Result{Code: "ok", Rows: map[string]string{
		"A": "1:1:1:0", "B": "2:3:3:1", "C": "2:4:2:0", "D": "5:6:5:0",
	}}
	h.run(wire.Command{Op: "plan", ID: "P", Day: 1}, nil, plan)
	h.ok(wire.Command{Op: "freeze", ID: "P", Day: 1})
	h.run(wire.Command{Op: "baseline", ID: "P"}, nil, plan)
	h.read(wire.Command{Op: "project", ID: "P"}, "U:Co:M:500:6:scheduled:400")
}

func TestMaterialCostsAndCertificateHandoff(t *testing.T) {
	h := charter(t, 3)
	h.ok(
		wire.Command{Op: "task", ID: "T", Ref: "P", Kind: "materials", Units: 1, Amount: 200},
		wire.Command{Op: "freeze", ID: "P", Day: 1},
	)
	h.peer(wire.Command{Op: "release", ID: "P", Actor: "R", Ref: "G"}, "charter",
		wire.Command{Op: "sign", ID: "P", Actor: "R", Ref: "G", Site: "U", Key: "project", Kind: "procure", Amount: 200},
		wire.Result{Code: "ok"}, "ok")
	h.read(wire.Command{Op: "activity", ID: "T"}, "P:materials:1:200:unstarted:-:0:0:0:0")
	h.ok(wire.Command{Op: "start", ID: "T", Actor: "L"})
	post := wire.Command{Op: "post", ID: "X", Ref: "T", Key: "E"}
	entry := wire.Command{Op: "entry", ID: "E"}
	h.peer(post, "plant", entry, wire.Result{Code: "missing"}, "missing")
	h.peer(post, "plant", entry, projection("E", "J:1:W:150:55:95:110"), "budget")
	h.peer(post, "plant", entry, projection("E", "J:1:W:140:15:95:60"), "ok")
	h.ok(
		wire.Command{Op: "update", ID: "T", Units: 100, Actor: "L"},
		wire.Command{Op: "check", ID: "T", Actor: "Q", Kind: "pass"},
		wire.Command{Op: "close", ID: "P"},
	)
	a := history{t: t, handler: projects.Assets}
	a.run(wire.Command{Op: "acquire", ID: "A", Ref: "P", Actor: "C"}, func(service string, c wire.Command) wire.Result {
		if service != "project" || c != (wire.Command{Op: "certificate", ID: "P"}) {
			t.Fatalf("unexpected certificate lookup %s %+v", service, c)
		}
		_, result := projects.Project(h.previous, c, nil)
		return result
	}, wire.Result{Code: "ok"})
	a.read(wire.Command{Op: "register", ID: "A"}, "P:Co:U:155:C:building:0")
}

func TestLostSignatureAndLateAcceptance(t *testing.T) {
	h := charter(t, 15)
	h.ok(
		wire.Command{Op: "task", ID: "A", Ref: "P", Kind: "labor", Units: 1, Amount: 100},
		wire.Command{Op: "task", ID: "B", Ref: "P", Kind: "external", Units: 8, Amount: 200},
		wire.Command{Op: "precede", ID: "B", Ref: "A"},
		wire.Command{Op: "freeze", ID: "P", Day: 2},
	)
	release := wire.Command{Op: "release", ID: "P", Actor: "R", Ref: "Right"}
	sign := wire.Command{Op: "sign", ID: "P", Actor: "R", Ref: "Right", Site: "U", Key: "project", Kind: "procure", Amount: 300}
	h.peer(release, "charter", sign, wire.Result{Code: "lost"}, "deferred")
	h.read(wire.Command{Op: "project", ID: "P"}, "U:Co:M:500:15:scheduled:300")
	h.peer(release, "charter", sign, wire.Result{Code: "ok"}, "ok")
	h.expect(release, "conflict")
	h.expect(wire.Command{Op: "start", ID: "A", Actor: "L"}, "early")
	h.ok(wire.Command{Op: "advance", Day: 4}, wire.Command{Op: "start", ID: "A", Actor: "L"})
	charge := wire.Command{Op: "post", ID: "X", Ref: "A", Key: "Source"}
	shift := wire.Command{Op: "record", ID: "Source"}
	h.peer(charge, "roster", shift, projection("Source", "W:O:U:Co:I:2:5:30:3:111"), "ok")
	h.expect(wire.Command{Op: "post", ID: "Y", Ref: "A", Key: "Source"}, "duplicate")
	h.ok(
		wire.Command{Op: "update", ID: "A", Units: 100, Actor: "L"},
		wire.Command{Op: "check", ID: "A", Actor: "Q", Kind: "pass"},
	)
	startB := wire.Command{Op: "start", ID: "B", Actor: "L"}
	h.expect(startB, "blocked")
	h.ok(wire.Command{Op: "advance", Day: 5}, startB)
	for _, id := range []string{"V", "W"} {
		h.ok(wire.Command{Op: "change", ID: id, Ref: "B", Actor: "M", Amount: 55})
	}
	h.ok(wire.Command{Op: "decide", ID: "V", Actor: "R", Kind: "accept"})
	h.expect(wire.Command{Op: "decide", ID: "W", Actor: "R", Kind: "accept"}, "stale")
	post := wire.Command{Op: "post", ID: "Y", Ref: "B", Key: "Source"}
	transfer := wire.Command{Op: "wire", ID: "Source"}
	h.peer(post, "treasury", transfer, projection("Source", "F:202:3:10:M:G:A:pending"), "waiting")
	h.peer(post, "treasury", transfer, projection("Source", "F:202:3:10:M:G:A:final"), "ok")
	h.read(wire.Command{Op: "cost", ID: "Y"}, "B:Source:205")
	finish := wire.Command{Op: "update", ID: "B", Units: 100, Actor: "L"}
	h.ok(finish, wire.Command{Op: "check", ID: "B", Actor: "Q", Kind: "rework"})
	h.read(wire.Command{Op: "report", ID: "P"}, "100:227:295:127:-68")
	h.expect(wire.Command{Op: "close", ID: "P"}, "incomplete")
	h.ok(finish, wire.Command{Op: "check", ID: "B", Actor: "Q", Kind: "pass"})
	h.expect(wire.Command{Op: "close", ID: "P"}, "pending")
	h.ok(
		wire.Command{Op: "decide", ID: "W", Actor: "R", Kind: "deny"},
		wire.Command{Op: "close", ID: "P"},
		wire.Command{Op: "archive", ID: "P"},
		wire.Command{Op: "advance", Day: 20},
	)
	h.read(wire.Command{Op: "report", ID: "P"}, "100:355:295:255:60")
	h.read(wire.Command{Op: "certificate", ID: "P", Version: 1}, "Co:U:2:5:500:295")
	h.read(wire.Command{Op: "certificate", ID: "P"}, "Co:U:2:5:500:295:M")
}
