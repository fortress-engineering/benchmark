package continuity_test

import (
	"testing"

	"network/group/continuity"
	"network/wire"
)

func fieldHistory(t *testing.T, ids ...string) *history {
	t.Helper()
	h := &history{t: t, handler: continuity.Outage}
	h.call = func(name string, c command) wire.Result {
		if c != (command{Op: c.Op, ID: c.ID}) {
			t.Fatalf("extra peer fields %+v", c)
		}
		switch name + "." + c.Op {
		case "assets.register":
			return projection(c.ID, "P:C:U:10:owner:active:1")
		case "roster.credential":
			switch c.ID {
			case "old":
				return projection(c.ID, "w:power:1:current")
			case "void":
				return projection(c.ID, "w:power:1:revoked")
			case "data":
				return projection(c.ID, "w:data:90:current")
			case "cert":
				return projection(c.ID, "w:power:90:current")
			}
		}
		t.Fatalf("unexpected peer %s %+v", name, c)
		return wire.Result{}
	}
	for _, id := range ids {
		h.ok(command{Op: "commission", ID: id, Ref: "asset" + id, Actor: "custodian", Amount: 100, Kind: "power"})
	}
	return h
}

func TestImpactUsesShortestPathsAndDowntimeUnion(t *testing.T) {
	h := fieldHistory(t, "A", "B", "C", "D")
	h.step(command{Op: "impact"}, "ok", map[string]string{})
	h.ok(command{Op: "depend", ID: "B", Ref: "A"}, command{Op: "depend", ID: "C", Ref: "A"},
		command{Op: "depend", ID: "D", Ref: "B"}, command{Op: "depend", ID: "D", Ref: "C"},
		command{Op: "depend", ID: "D", Ref: "A"})
	h.step(command{Op: "critical", ID: "A"}, "ok", map[string]string{"B": "1", "C": "1", "D": "1"})
	h.ok(command{Op: "isolate", ID: "D", Ref: "A"})
	h.step(command{Op: "critical", ID: "A"}, "ok", map[string]string{"B": "1", "C": "1", "D": "2"})
	h.reject(command{Op: "suspend", ID: "A"}, "linked")
	h.ok(command{Op: "report", ID: "z", Ref: "A", Kind: "fire", Actor: "r"}, command{Op: "advance", Day: 3},
		command{Op: "report", ID: "a", Ref: "B", Kind: "outage", Actor: "r"})
	h.reject(command{Op: "suspend", ID: "A"}, "busy")
	h.reject(command{Op: "depend", ID: "D", Ref: "B"}, "duplicate")
	h.reject(command{Op: "depend", ID: "A", Ref: "D"}, "cycle")
	h.reject(command{Op: "depend", ID: "D", Ref: "A"}, "busy")
	h.step(command{Op: "impact"}, "ok", map[string]string{"A": "z", "B": "a,z", "C": "z", "D": "a,z"})
	h.ok(command{Op: "advance", Day: 5}, command{Op: "isolate", ID: "D", Ref: "C"}, command{Op: "isolate", ID: "D", Ref: "B"},
		command{Op: "suspend", ID: "D"}, command{Op: "advance", Day: 8})
	h.read("facility", "D", "assetD:U:custodian:100:power:suspended:4")
	h.read("ledger", "loss", "8:3:3:2500")
	h.ok(command{Op: "reopen", ID: "D"})
	h.read("ledger", "loss", "8:4:3:2500")
}

func TestWorkerExclusivityReworkAndDirectLoss(t *testing.T) {
	h := fieldHistory(t, "A", "B")
	for _, id := range []string{"A", "B"} {
		h.ok(command{Op: "report", ID: id, Ref: id, Kind: "fire", Actor: "r"},
			command{Op: "triage", ID: id, Actor: "custodian", Units: 24})
	}
	dispatch := func(id, key string) command { return command{Op: "dispatch", ID: id, Key: key, Ref: "w"} }
	h.ok(command{Op: "advance", Day: 24}, dispatch("A", "old"))
	h.reject(dispatch("B", "data"), "mismatch")
	h.reject(dispatch("B", "cert"), "busy")
	h.ok(command{Op: "recall", ID: "A", Actor: "custodian"}, command{Op: "advance", Day: 25})
	h.read("event", "A", "A:r:1:assessed:24:-:0:0")
	h.reject(dispatch("A", "old"), "expired")
	h.reject(dispatch("A", "void"), "conflict")
	h.step(command{Op: "overdue"}, "ok", map[string]string{})
	h.ok(dispatch("A", "cert"), command{Op: "begin", ID: "A", Ref: "w"}, command{Op: "restore", ID: "A", Ref: "w", Amount: 999999})
	h.reject(dispatch("B", "cert"), "busy")
	h.reject(command{Op: "verify", ID: "A", Actor: "r", Kind: "pass"}, "separation")
	h.ok(command{Op: "verify", ID: "A", Actor: "v", Kind: "retry"}, command{Op: "advance", Day: 26})
	h.reject(command{Op: "restore", ID: "A", Ref: "w", Amount: 2}, "invalid")
	h.ok(command{Op: "restore", ID: "A", Ref: "w", Amount: 1}, command{Op: "verify", ID: "A", Actor: "v", Kind: "pass"}, dispatch("B", "cert"))
	h.read("overdue", "B", "1")
	h.read("finding", "A", "assetA:U:1:26:1:1000000:2500")
	h.step(command{Op: "finding", ID: "A", Version: 1}, "ok", map[string]string{"A": "assetA:U:1:26:1:1000000"})
	h.read("event", "A", "A:r:1:closed:24:w:1000000:26")
}

func TestCommissionPeerFailureAndRetry(t *testing.T) {
	h := fieldHistory(t)
	c := command{Op: "commission", ID: "A", Ref: "asset", Actor: "custodian", Amount: 1, Kind: "data"}
	normal := h.call
	for fault, code := range map[string]string{"offline": "deferred", "lost": "deferred", "missing": "missing"} {
		h.call = func(string, command) wire.Result { return wire.Result{Code: fault} }
		h.reject(c, code)
	}
	h.call = normal
	h.ok(c)
	h.call = nil
	h.reject(c, "duplicate")
	c.ID = "B"
	h.reject(c, "duplicate")
	c.Ref, c.Amount = "other", 0
	h.reject(c, "invalid")
}
