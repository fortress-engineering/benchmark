package projects_test

import (
	"network/group/projects"
	"network/wire"
	"testing"
)

func commission(t *testing.T) *history {
	t.Helper()
	h := &history{t: t, handle: projects.Assets}
	h.peer("project", wire.Command{Op: "certificate", ID: "P"}, wire.Result{Code: "ok", Rows: map[string]string{"P": "C:U:1:3:120:101:M"}})
	h.apply(wire.Command{Op: "acquire", ID: "A", Ref: "P", Actor: "F"})
	h.call = nil
	h.expect(wire.Command{Op: "acquire", ID: "B", Ref: "P", Actor: "F"}, "duplicate", nil)
	h.apply(wire.Command{Op: "component", ID: "Old", Ref: "A", Amount: 80, Units: 9}, wire.Command{Op: "remove", ID: "Old"}, wire.Command{Op: "component", ID: "E", Ref: "A", Amount: 101, Tax: 6, Units: 3})
	activate := wire.Command{Op: "activate", ID: "A", Actor: "D", Key: "K"}
	sign := wire.Command{Op: "sign", ID: "A", Actor: "D", Ref: "K", Site: "U", Key: "assets", Kind: "procure", Amount: 101}
	for _, code := range []string{"offline", "lost"} {
		h.peer("charter", sign, wire.Result{Code: code})
		h.expect(activate, "deferred", nil)
	}
	h.read(wire.Command{Op: "part", ID: "E"}, "A:101:6:3:staged:0:0:0:0")
	h.peer("charter", sign, wire.Result{Code: "ok"})
	h.apply(activate)
	h.call = nil
	return h
}

func TestDepreciationAndProspectiveReassessment(t *testing.T) {
	h := commission(t)
	schedule := wire.Command{Op: "schedule", ID: "E"}
	charge := wire.Command{Op: "charge", ID: "E"}
	h.expect(schedule, "ok", map[string]string{"1": "31", "2": "32", "3": "32"})
	h.apply(charge, wire.Command{Op: "close", ID: "M1"})
	h.read(wire.Command{Op: "statement", ID: "M1"}, "1:101:31:0:70:0")
	h.apply(wire.Command{Op: "assess", ID: "R", Ref: "E", Actor: "F", Amount: 41, Units: 2})
	h.expect(charge, "pending", nil)
	h.expect(wire.Command{Op: "close", ID: "M2"}, "pending", nil)
	h.apply(wire.Command{Op: "decide", ID: "R", Actor: "D", Kind: "approve"})
	h.read(wire.Command{Op: "assessment", ID: "R"}, "E:2:41:2:approved:29")
	h.expect(schedule, "ok", map[string]string{"2": "17", "3": "18"})
	h.apply(charge)
	h.expect(schedule, "ok", map[string]string{"3": "18"})
	h.read(wire.Command{Op: "detail", ID: "E", Day: 2}, "41:17:24")
	h.apply(wire.Command{Op: "close", ID: "M2"}, charge)
	h.read(wire.Command{Op: "statement", ID: "M2"}, "2:101:17:29:24:0")
	h.expect(schedule, "ok", map[string]string{})
	h.expect(wire.Command{Op: "dispose", ID: "E", Actor: "D", Amount: 5}, "posted", nil)
	h.apply(wire.Command{Op: "undo", ID: "E", Actor: "F"})
	h.expect(wire.Command{Op: "detail", ID: "E", Day: 3}, "missing", nil)
	h.expect(schedule, "ok", map[string]string{"3": "18"})
	h.read(wire.Command{Op: "part", ID: "E"}, "A:101:6:3:service:24:2:48:29")
	h.apply(charge, wire.Command{Op: "close", ID: "M3"})
	h.read(wire.Command{Op: "statement", ID: "M3"}, "3:101:18:0:6:0")
	h.apply(wire.Command{Op: "dispose", ID: "E", Actor: "D", Amount: 5}, wire.Command{Op: "close", ID: "M4"})
	h.read(wire.Command{Op: "sale", ID: "E"}, "4:D:5:-1")
	h.read(wire.Command{Op: "statement", ID: "M4"}, "4:0:0:0:0:-1")
	h.read(wire.Command{Op: "statement", ID: "M1"}, "1:101:31:0:70:0")
	h.read(wire.Command{Op: "part", ID: "E", Version: 1}, "A:101:6:3:disposed:6:3")
	h.read(wire.Command{Op: "register", ID: "A"}, "P:C:U:101:F:retired:1")
}

func TestLossSurvivesImmediateDisposal(t *testing.T) {
	h := commission(t)
	h.apply(wire.Command{Op: "assess", ID: "R", Ref: "E", Actor: "F", Amount: 6, Units: 1}, wire.Command{Op: "decide", ID: "R", Actor: "D", Kind: "approve"})
	h.expect(wire.Command{Op: "schedule", ID: "E"}, "ok", map[string]string{"1": "0"})
	h.apply(wire.Command{Op: "dispose", ID: "E", Actor: "D", Amount: 15}, wire.Command{Op: "close", ID: "M1"})
	h.read(wire.Command{Op: "statement", ID: "M1"}, "1:0:0:95:0:9")
}

func TestCorruptSnapshotFailsClosed(t *testing.T) {
	h := commission(t)
	h.state[len(h.state)-1] ^= 1
	defer func() {
		if recover() == nil {
			t.Fatal("accepted damaged snapshot")
		}
	}()
	projects.Assets(h.state, wire.Command{Op: "current"}, nil)
}
