package continuity_test

import (
	"network/group/continuity"
	"network/wire"
	"testing"
)

func field(t *testing.T, ids ...string) *authority {
	t.Helper()
	a := &authority{t: t, handle: continuity.Outage}
	a.peer = func(service string, r cmd) wire.Result {
		if service == "assets" && r == (cmd{Op: "register", ID: r.ID}) {
			return peerRow(r.ID, "project:company:u:77:controller:active:1")
		}
		if service == "roster" && r == (cmd{Op: "credential", ID: r.ID}) {
			switch r.ID {
			case "day":
				return peerRow(r.ID, "w:power:1:current")
			case "current":
				return peerRow(r.ID, "w:power:10:current")
			case "revoked":
				return peerRow(r.ID, "w:power:1:revoked")
			case "lost":
				return wire.Result{Code: "lost"}
			}
		}
		t.Fatalf("unexpected request %s %+v", service, r)
		return wire.Result{}
	}
	for _, id := range ids {
		a.ok(cmd{Op: "commission", ID: id, Ref: "asset" + id, Amount: 10, Kind: "power", Actor: "owner"})
	}
	return a
}

func TestOverlappingCascades(t *testing.T) {
	a := field(t, "A", "B", "C", "D")
	a.peer = nil
	a.check(cmd{Op: "impact"}, "ok", map[string]string{})
	for _, edge := range []string{"BA", "CA", "DB", "DC", "DA"} {
		a.ok(cmd{Op: "depend", ID: edge[:1], Ref: edge[1:]})
	}
	a.check(cmd{Op: "critical", ID: "A"}, "ok", map[string]string{"B": "1", "C": "1", "D": "1"})
	a.ok(cmd{Op: "isolate", ID: "D", Ref: "A"})
	a.check(cmd{Op: "critical", ID: "A"}, "ok", map[string]string{"B": "1", "C": "1", "D": "2"})
	a.ok(cmd{Op: "report", ID: "z", Ref: "A", Kind: "fire", Actor: "one"})
	a.ok(cmd{Op: "advance", Day: 3})
	a.ok(cmd{Op: "report", ID: "a", Ref: "B", Kind: "outage", Actor: "two"})
	a.reject(cmd{Op: "depend", ID: "A", Ref: "D"}, "cycle")
	a.reject(cmd{Op: "depend", ID: "B", Ref: "A"}, "duplicate")
	a.reject(cmd{Op: "depend", ID: "B", Ref: "C"}, "busy")
	a.reject(cmd{Op: "suspend", ID: "B"}, "busy")
	a.reject(cmd{Op: "suspend", ID: "C"}, "linked")
	a.check(cmd{Op: "impact"}, "ok", map[string]string{"A": "z", "B": "a,z", "C": "z", "D": "a,z"})
	a.ok(cmd{Op: "advance", Day: 6})
	a.check(cmd{Op: "ledger"}, "ok", map[string]string{"loss": "6:4:4:200"})
	a.ok(cmd{Op: "isolate", ID: "C", Ref: "A"})
	a.ok(cmd{Op: "isolate", ID: "D", Ref: "C"})
	a.ok(cmd{Op: "suspend", ID: "C"})
	a.ok(cmd{Op: "isolate", ID: "B", Ref: "A"})
	a.check(cmd{Op: "impact"}, "ok", map[string]string{"A": "z", "B": "a", "D": "a"})
	a.ok(cmd{Op: "advance", Day: 10})
	a.check(cmd{Op: "ledger"}, "ok", map[string]string{"loss": "10:3:3:320"})
	a.ok(cmd{Op: "reopen", ID: "C"})
	a.read("facility", "C", "assetC:u:owner:10:power:operating:5")
	a.read("facility", "D", "assetD:u:owner:10:power:operating:9")
}

func TestDispatchRetryAndWorkerRelease(t *testing.T) {
	a := field(t, "A", "B")
	for _, id := range []string{"A", "B"} {
		a.ok(cmd{Op: "report", ID: id, Ref: id, Kind: "fire", Actor: "reporter"})
		a.ok(cmd{Op: "triage", ID: id, Actor: "owner", Units: 23})
	}
	a.ok(cmd{Op: "advance", Day: 24})
	a.check(cmd{Op: "overdue"}, "ok", map[string]string{})
	a.reject(cmd{Op: "dispatch", ID: "A", Ref: "w", Key: "lost"}, "deferred")
	a.ok(cmd{Op: "dispatch", ID: "A", Ref: "w", Key: "day"})
	a.ok(cmd{Op: "begin", ID: "A", Ref: "w"})
	a.ok(cmd{Op: "restore", ID: "A", Ref: "w", Amount: 999_999})
	a.reject(cmd{Op: "dispatch", ID: "B", Ref: "w", Key: "day"}, "busy")
	a.reject(cmd{Op: "verify", ID: "A", Actor: "reporter", Kind: "pass"}, "separation")
	a.ok(cmd{Op: "verify", ID: "A", Actor: "independent", Kind: "retry"})
	a.reject(cmd{Op: "restore", ID: "A", Ref: "w", Amount: 2}, "invalid")
	a.ok(cmd{Op: "recall", ID: "A", Actor: "owner"})
	a.read("event", "A", "A:reporter:1:assessed:23:-:999999:0")
	a.ok(cmd{Op: "advance", Day: 25})
	a.reject(cmd{Op: "dispatch", ID: "A", Ref: "w", Key: "day"}, "expired")
	a.reject(cmd{Op: "dispatch", ID: "A", Ref: "w", Key: "revoked"}, "conflict")
	a.reject(cmd{Op: "dispatch", ID: "A", Ref: "other", Key: "revoked"}, "mismatch")
	a.ok(cmd{Op: "dispatch", ID: "A", Ref: "w", Key: "current"})
	a.ok(cmd{Op: "begin", ID: "A", Ref: "w"})
	a.ok(cmd{Op: "restore", ID: "A", Ref: "w", Amount: 1})
	a.ok(cmd{Op: "verify", ID: "A", Actor: "independent", Kind: "pass"})
	a.ok(cmd{Op: "dispatch", ID: "B", Ref: "w", Key: "current"})
	a.ok(cmd{Op: "advance", Day: 26})
	a.check(cmd{Op: "overdue"}, "ok", map[string]string{"B": "2"})
	a.check(cmd{Op: "finding", ID: "A", Version: 1}, "ok", map[string]string{"A": "assetA:u:1:25:1:1000000"})
	a.read("finding", "A", "assetA:u:1:25:1:1000000:240")
	a.read("event", "A", "A:reporter:1:closed:23:w:1000000:25")
}
