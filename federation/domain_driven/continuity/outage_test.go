package continuity_test

import (
	"network/group/continuity"
	"network/wire"
	"testing"
)

func fieldTest(t *testing.T, ids ...string) *authority {
	a := &authority{t: t, handle: continuity.Outage}
	a.peer = func(service string, request command) wire.Result {
		switch service {
		case "assets":
			if request != (command{Op: "register", ID: request.ID}) {
				t.Fatalf("bad asset request %+v", request)
			}
			return wire.Result{Code: "ok", Rows: rows{request.ID: "proj:company:unit:10:ctl:active:1"}}
		case "roster":
			if request != (command{Op: "credential", ID: request.ID}) {
				t.Fatalf("bad roster request %+v", request)
			}
			return wire.Result{Code: "ok", Rows: rows{request.ID: "worker:power:" + request.ID + ":current"}}
		default:
			t.Fatalf("unexpected service %s", service)
			return wire.Result{}
		}
	}
	a.check(command{Op: "impact"}, "ok", rows{})
	for _, id := range ids {
		a.ok(command{Op: "commission", ID: id, Ref: "asset" + id, Actor: "owner", Amount: 10, Kind: "power"})
	}
	return a
}

func TestCascadeOverlapAndIsolation(t *testing.T) {
	a := fieldTest(t, "A", "B", "C", "D", "E")
	a.ok(
		command{Op: "depend", ID: "B", Ref: "A"},
		command{Op: "depend", ID: "C", Ref: "A"},
		command{Op: "depend", ID: "D", Ref: "B"},
		command{Op: "depend", ID: "D", Ref: "C"},
		command{Op: "depend", ID: "D", Ref: "A"},
	)
	a.check(command{Op: "critical", ID: "A"}, "ok", rows{"B": "1", "C": "1", "D": "1"})
	a.check(command{Op: "depend", ID: "A", Ref: "D"}, "cycle", nil)
	a.ok(command{Op: "isolate", ID: "D", Ref: "A"})
	a.check(command{Op: "critical", ID: "A"}, "ok", rows{"B": "1", "C": "1", "D": "2"})
	a.ok(
		command{Op: "report", ID: "z", Ref: "A", Actor: "r", Kind: "outage"},
		command{Op: "advance", Day: 5},
		command{Op: "report", ID: "a", Ref: "B", Actor: "r", Kind: "fire"},
		command{Op: "advance", Day: 10},
	)
	a.check(command{Op: "depend", ID: "E", Ref: "D"}, "busy", nil)
	a.check(command{Op: "suspend", ID: "A"}, "busy", nil)
	a.check(command{Op: "suspend", ID: "C"}, "linked", nil)
	a.check(command{Op: "impact"}, "ok", rows{"A": "z", "B": "a,z", "C": "z", "D": "a,z"})
	a.read("facility", "D", "assetD:unit:owner:10:power:operating:9")
	a.check(command{Op: "ledger"}, "ok", rows{"loss": "10:5:4:360"})
	a.ok(command{Op: "isolate", ID: "D", Ref: "B"})
	a.check(command{Op: "impact"}, "ok", rows{"A": "z", "B": "a,z", "C": "z", "D": "z"})
	a.ok(command{Op: "isolate", ID: "D", Ref: "C"}, command{Op: "suspend", ID: "D"}, command{Op: "advance", Day: 11})
	a.check(command{Op: "ledger"}, "ok", rows{"loss": "11:4:3:390"})
	a.ok(command{Op: "reopen", ID: "D"})
	a.read("facility", "D", "assetD:unit:owner:10:power:operating:9")
}

func TestRestorationAndFindings(t *testing.T) {
	a := fieldTest(t, "A", "B")
	for _, id := range []string{"A", "B"} {
		a.ok(command{Op: "report", ID: id, Ref: id, Actor: "reporter", Kind: "fire"},
			command{Op: "triage", ID: id, Actor: "owner", Units: 22})
	}
	a.ok(command{Op: "advance", Day: 24}, command{Op: "dispatch", ID: "A", Ref: "worker", Key: "1"},
		command{Op: "begin", ID: "A", Ref: "worker"}, command{Op: "restore", ID: "A", Ref: "worker", Amount: 12})
	a.check(command{Op: "verify", ID: "A", Actor: "reporter", Kind: "pass"}, "separation", nil)
	a.check(command{Op: "dispatch", ID: "B", Ref: "worker", Key: "1"}, "busy", nil)
	a.ok(command{Op: "verify", ID: "A", Actor: "audit", Kind: "retry"})
	a.check(command{Op: "restore", ID: "A", Ref: "worker", Amount: 999989}, "invalid", nil)
	a.ok(command{Op: "recall", ID: "A", Actor: "owner"}, command{Op: "advance", Day: 25})
	a.read("event", "A", "A:reporter:1:assessed:22:-:12:0")
	a.check(command{Op: "dispatch", ID: "A", Ref: "worker", Key: "1"}, "expired", nil)
	a.ok(command{Op: "dispatch", ID: "A", Ref: "worker", Key: "2"}, command{Op: "begin", ID: "A", Ref: "worker"},
		command{Op: "restore", ID: "A", Ref: "worker", Amount: 8}, command{Op: "verify", ID: "A", Actor: "audit", Kind: "pass"},
		command{Op: "dispatch", ID: "B", Ref: "worker", Key: "2"}, command{Op: "advance", Day: 30})
	a.check(command{Op: "overdue"}, "ok", rows{"B": "7"})
	a.check(command{Op: "finding", ID: "A", Version: 1}, "ok", rows{"A": "assetA:unit:1:25:2:20"})
	a.read("finding", "A", "assetA:unit:1:25:2:20:240")
}
