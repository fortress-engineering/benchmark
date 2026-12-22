package continuity_test

import (
	"testing"

	"network/group/continuity"
	"network/wire"
)

// First delivery commits the signature but loses the reply. A retry
// can recover only by replaying the same request, including its identity.
func insurer(t *testing.T, limit int) *authority {
	t.Helper()
	a := &authority{t: t, handle: continuity.Cover}
	signed := make(map[string]cmd)
	a.peer = func(service string, c cmd) wire.Result {
		switch service + "." + c.Op {
		case "charter.unit":
			if c == (cmd{Op: "unit", ID: "u"}) {
				return peerRow("u", "company:supervisor:9999:active")
			}
		case "charter.sign":
			expected := map[string]cmd{
				"policy": {Op: "sign", ID: "policy", Ref: "m", Site: "u", Key: "cover", Actor: "binder", Kind: "procure", Amount: limit},
				"p/A":    {Op: "sign", ID: "p/A", Ref: "r", Site: "u", Key: "cover", Actor: "payer", Kind: "receive", Amount: 3},
				"p/C":    {Op: "sign", ID: "p/C", Ref: "r", Site: "u", Key: "cover", Actor: "payer", Kind: "receive", Amount: 24},
			}
			if c != expected[c.ID] {
				t.Fatalf("unexpected signature %+v", c)
			}
			if prior, ok := signed[c.ID]; ok {
				if prior != c {
					return wire.Result{Code: "disputed"}
				}
				return wire.Result{Code: "ok"}
			}
			signed[c.ID] = c
			return wire.Result{Code: "lost"}
		case "outage.finding":
			if c != (cmd{Op: "finding", ID: c.ID}) {
				t.Fatalf("unexpected finding request %+v", c)
			}
			switch c.ID {
			case "later":
				return peerRow(c.ID, "asset:u:25:25:0:0:0")
			case "past":
				return peerRow(c.ID, "asset:u:1:24:0:0:0")
			case "missing":
				return wire.Result{Code: "missing"}
			default:
				return peerRow(c.ID, "asset:u:24:25:0:10:70")
			}
		case "treasury.wire":
			if c != (cmd{Op: "wire", ID: c.ID}) {
				t.Fatalf("unexpected transfer request %+v", c)
			}
			if c.ID == "held" {
				return peerRow(c.ID, "f:999:1:3:maker:m:approver:posted")
			}
			if c.ID == "offline" {
				return wire.Result{Code: "offline"}
			}
			return peerRow(c.ID, "f:"+c.ID+":1:3:maker:m:approver:final")
		}
		t.Fatalf("unexpected call %s %+v", service, c)
		return wire.Result{}
	}
	a.ok(cmd{Op: "quote", ID: "policy", Actor: "underwriter", Site: "u", Amount: limit, Tax: 5000, Units: 5})
	bind := cmd{Op: "bind", ID: "policy", Actor: "binder", Ref: "m", Day: 1}
	a.reject(bind, "deferred")
	a.ok(bind)
	a.reject(cmd{Op: "lapse", ID: "policy"}, "early")
	a.reject(cmd{Op: "notify", ID: "A", Ref: "policy", Key: "A", Actor: "client"}, "early")
	a.ok(cmd{Op: "advance", Day: 2})
	a.ok(cmd{Op: "lapse", ID: "policy"})
	return a
}

func TestDisputesShareOnePolicyLimit(t *testing.T) {
	a := insurer(t, 100)
	for _, id := range []string{"A", "B", "C"} {
		a.ok(cmd{Op: "notify", ID: id, Ref: "policy", Key: id, Actor: "client"})
		a.ok(cmd{Op: "adjust", ID: id, Actor: "adjuster", Amount: 70})
		a.ok(cmd{Op: "respond", ID: id, Actor: "client", Kind: "object"})
	}
	a.read("exposure", "policy", "100:0:0")
	a.check(cmd{Op: "history", ID: "C"}, "ok", map[string]string{"1": "adjuster:70:38:24"})
	a.reject(cmd{Op: "arbitrate", ID: "A", Actor: "adjuster", Kind: "revise"}, "separation")
	a.ok(cmd{Op: "arbitrate", ID: "A", Actor: "arbiter", Kind: "revise"})
	a.read("claim", "A", "policy:A:client:reopened:adjuster:0:0:1")
	a.read("exposure", "policy", "62:0:38")
	a.ok(cmd{Op: "adjust", ID: "A", Actor: "new", Amount: 1})
	a.ok(cmd{Op: "respond", ID: "A", Actor: "client", Kind: "agree"})
	a.check(cmd{Op: "history", ID: "A"}, "ok", map[string]string{"1": "adjuster:70:38:38", "2": "new:1:3:3"})
	a.ok(cmd{Op: "arbitrate", ID: "B", Actor: "arbiter", Kind: "deny"})
	a.ok(cmd{Op: "arbitrate", ID: "C", Actor: "arbiter", Kind: "uphold"})
	a.read("exposure", "policy", "27:0:73")
	a.reject(cmd{Op: "authorize", ID: "A", Actor: "new", Ref: "r"}, "separation")
	for _, id := range []string{"A", "C"} {
		authorize := cmd{Op: "authorize", ID: id, Actor: "payer", Ref: "r"}
		a.reject(authorize, "deferred")
		a.ok(authorize)
	}
	a.reject(cmd{Op: "apply", ID: "C", Ref: "offline"}, "deferred")
	a.reject(cmd{Op: "apply", ID: "C", Ref: "held"}, "waiting")
	a.reject(cmd{Op: "apply", ID: "C", Ref: "25"}, "excess")
	a.ok(cmd{Op: "apply", ID: "C", Ref: "20"})
	a.read("exposure", "policy", "7:20:73")
	a.reject(cmd{Op: "apply", ID: "A", Ref: "20"}, "duplicate")
	a.ok(cmd{Op: "apply", ID: "C", Ref: "4"})
	a.check(cmd{Op: "payments", ID: "C"}, "ok", map[string]string{"20": "20", "4": "4"})
	a.ok(cmd{Op: "advance", Day: 31})
	a.reject(cmd{Op: "close", ID: "policy"}, "early")
	a.ok(cmd{Op: "advance", Day: 32})
	a.reject(cmd{Op: "notify", ID: "D", Ref: "policy", Key: "B", Actor: "client"}, "duplicate")
	a.reject(cmd{Op: "notify", ID: "D", Ref: "policy", Key: "past", Actor: "client"}, "late")
	a.ok(cmd{Op: "notify", ID: "D", Ref: "policy", Key: "D", Actor: "client"})
	a.ok(cmd{Op: "adjust", ID: "D", Actor: "adjuster", Amount: 70})
	a.ok(cmd{Op: "withdraw", ID: "D", Actor: "client"})
	a.reject(cmd{Op: "close", ID: "policy"}, "pending")
	a.ok(cmd{Op: "apply", ID: "A", Ref: "3"})
	a.ok(cmd{Op: "close", ID: "policy"})
	a.read("statement", "policy", "4:1:27:73:320")
	a.read("exposure", "policy", "0:27:73")
}

func TestZeroReservation(t *testing.T) {
	a := insurer(t, 10)
	a.reject(cmd{Op: "notify", ID: "A", Ref: "policy", Key: "later", Actor: "client"}, "uncovered")
	a.reject(cmd{Op: "notify", ID: "A", Ref: "policy", Key: "missing", Actor: "client"}, "missing")
	for _, id := range []string{"A", "B"} {
		a.ok(cmd{Op: "notify", ID: id, Ref: "policy", Key: id, Actor: "client"})
		a.read("loss", id, "asset:24:25:10:70")
		a.reject(cmd{Op: "adjust", ID: id, Actor: "adjuster", Amount: 71}, "invalid")
		a.ok(cmd{Op: "adjust", ID: id, Actor: "adjuster", Amount: 70})
		a.ok(cmd{Op: "respond", ID: id, Actor: "client", Kind: "agree"})
	}
	a.reject(cmd{Op: "clear", ID: "A"}, "conflict")
	a.reject(cmd{Op: "authorize", ID: "B", Actor: "payer", Ref: "m"}, "empty")
	a.ok(cmd{Op: "clear", ID: "B"})
	a.read("claim", "B", "policy:B:client:settled:adjuster:0:0:1")
	a.read("exposure", "policy", "10:0:0")
}
