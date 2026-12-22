package projects_test

import (
	"testing"

	"network/group/projects"
	"network/wire"
)

func commissioned(t *testing.T) *history {
	t.Helper()
	h := &history{t: t, handler: projects.Assets}
	acquire := wire.Command{Op: "acquire", ID: "A", Ref: "P", Actor: "C"}
	cert := wire.Command{Op: "certificate", ID: "P"}
	h.peer(acquire, "project", cert, wire.Result{Code: "offline"}, "deferred")
	h.peer(acquire, "project", cert, projection("P", "Co:U:1:2:200:105:M"), "ok")
	h.expect(wire.Command{Op: "acquire", ID: "B", Ref: "P", Actor: "C"}, "duplicate")
	activate := wire.Command{Op: "activate", ID: "A", Actor: "R", Key: "G"}
	h.ok(wire.Command{Op: "component", ID: "Old", Ref: "A", Amount: 50, Units: 1})
	h.expect(activate, "incomplete")
	h.ok(
		wire.Command{Op: "remove", ID: "Old"},
		wire.Command{Op: "component", ID: "X", Ref: "A", Amount: 105, Tax: 5, Units: 3},
	)
	sign := wire.Command{Op: "sign", ID: "A", Ref: "G", Actor: "R", Site: "U", Key: "assets", Kind: "procure", Amount: 105}
	h.peer(activate, "charter", sign, wire.Result{Code: "lost"}, "deferred")
	h.read(wire.Command{Op: "part", ID: "X"}, "A:105:5:3:staged:0:0:0:0")
	h.peer(activate, "charter", sign, wire.Result{Code: "ok"}, "ok")
	h.read(wire.Command{Op: "part", ID: "Old"}, "A:50:0:1:removed:0:0:0:0")
	return h
}

func TestReassessmentAndFinalChargeReversal(t *testing.T) {
	h := commissioned(t)
	schedule := wire.Command{Op: "schedule", ID: "X"}
	h.run(schedule, nil, wire.Result{Code: "ok", Rows: map[string]string{"1": "33", "2": "33", "3": "34"}})
	charge := wire.Command{Op: "charge", ID: "X"}
	h.ok(charge)
	h.expect(charge, "conflict")
	assess := wire.Command{Op: "assess", ID: "V", Ref: "X", Actor: "C", Amount: 54, Units: 2}
	h.expect(assess, "posted")
	h.ok(wire.Command{Op: "close", ID: "One"}, assess)
	h.expect(charge, "pending")
	h.expect(wire.Command{Op: "close", ID: "Two"}, "pending")
	h.expect(wire.Command{Op: "decide", ID: "V", Actor: "C", Kind: "approve"}, "separation")
	h.ok(wire.Command{Op: "decide", ID: "V", Actor: "Q", Kind: "approve"})
	h.read(wire.Command{Op: "assessment", ID: "V"}, "X:2:54:2:approved:18")
	h.run(schedule, nil, wire.Result{Code: "ok", Rows: map[string]string{"2": "24", "3": "25"}})
	h.ok(charge, wire.Command{Op: "close", ID: "Two"}, charge)
	h.read(wire.Command{Op: "part", ID: "X"}, "A:105:5:3:mature:5:3:82:18")
	h.run(schedule, nil, wire.Result{Code: "ok", Rows: map[string]string{}})
	detail := wire.Command{Op: "detail", ID: "X", Day: 3}
	h.read(detail, "30:25:5")
	h.ok(wire.Command{Op: "undo", ID: "X", Actor: "C"})
	h.expect(detail, "missing")
	h.expect(wire.Command{Op: "close", ID: "Three"}, "incomplete")
	h.read(wire.Command{Op: "part", ID: "X", Version: 1}, "A:105:5:3:service:30:2")
	h.run(schedule, nil, wire.Result{Code: "ok", Rows: map[string]string{"3": "25"}})
	h.ok(charge, wire.Command{Op: "close", ID: "Three"})
	h.read(detail, "30:25:5")
	h.ok(wire.Command{Op: "dispose", ID: "X", Actor: "R", Amount: 2}, wire.Command{Op: "close", ID: "Four"})
	h.read(wire.Command{Op: "sale", ID: "X"}, "4:R:2:-3")
	h.read(wire.Command{Op: "register", ID: "A"}, "P:Co:U:105:C:retired:1")
	h.read(wire.Command{Op: "statement", ID: "One"}, "1:105:33:0:72:0")
	h.read(wire.Command{Op: "statement", ID: "Two"}, "2:105:24:18:30:0")
	h.read(wire.Command{Op: "statement", ID: "Three"}, "3:105:25:0:5:0")
	h.read(wire.Command{Op: "statement", ID: "Four"}, "4:0:0:0:0:-3")
}

func TestMultipleAssessmentsBeforeDisposal(t *testing.T) {
	h := commissioned(t)
	for _, v := range []struct {
		id, decision string
		value        int
	}{{"A", "approve", 20}, {"B", "reject", 12}, {"C", "approve", 5}} {
		h.ok(
			wire.Command{Op: "assess", ID: v.id, Ref: "X", Actor: "C", Amount: v.value, Units: 2},
			wire.Command{Op: "decide", ID: v.id, Actor: "Q", Kind: v.decision},
		)
	}
	h.ok(wire.Command{Op: "charge", ID: "X"})
	h.read(wire.Command{Op: "detail", ID: "X", Day: 1}, "5:0:5")
	sell := wire.Command{Op: "dispose", ID: "X", Actor: "Q", Amount: 15}
	h.expect(sell, "posted")
	h.ok(wire.Command{Op: "undo", ID: "X", Actor: "C"}, sell, wire.Command{Op: "close", ID: "One"})
	h.read(wire.Command{Op: "part", ID: "X"}, "A:105:5:2:disposed:5:0:0:100")
	h.read(wire.Command{Op: "statement", ID: "One"}, "1:0:0:100:0:10")
}
