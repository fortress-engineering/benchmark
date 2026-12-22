package finance_test

import (
	"testing"

	"network/group/finance"
	"network/wire"
)

// Use the real charter so that a lost reply still consumes authority.
type settlement struct {
	*client
	registry                *client
	lose                    bool
	switchOp, reply, record string
}

func (s *settlement) call(service string, cmd wire.Command) wire.Result {
	s.t.Helper()
	var result wire.Result
	switch service {
	case "charter":
		s.registry.snapshot, result = finance.Charter(s.registry.snapshot, cmd, nil)
	case "switchboard":
		expected := wire.Command{Op: s.switchOp, ID: "W", Ref: "P", Key: "Q", Kind: "Local", Amount: 105, Tax: 11}
		if s.switchOp == "record" {
			expected = wire.Command{Op: "record", ID: "W"}
		}
		if s.switchOp == "" || cmd != expected {
			s.t.Fatalf("got %+v want %+v", cmd, expected)
		}
		s.switchOp = ""
		result.Code = s.reply
		if cmd.Op == "record" && result.Code == "ok" {
			result.Rows = map[string]string{"W": s.record}
		}
	default:
		s.t.Fatalf("unexpected service %s", service)
	}
	if s.lose {
		s.lose = false
		if result.Code != "ok" {
			s.t.Fatalf("expected successful peer commit, got %+v", result)
		}
		return wire.Result{Code: "lost"}
	}
	return result
}

func heldWire(t *testing.T) *settlement {
	s := &settlement{client: &client{t: t, handle: finance.Treasury}, registry: organization(t)}
	s.peer = s.call
	s.registry.apply(wire.Command{Op: "company", ID: "B", Actor: "Other", Kind: "USD"},
		wire.Command{Op: "branch", ID: "V", Ref: "B", Actor: "Boss", Amount: 500},
		wire.Command{Op: "grant", ID: "N", Ref: "V", Actor: "Bob", Key: "Boss", Kind: "receive", Amount: 200, Day: 5})
	s.apply(wire.Command{Op: "pocket", ID: "P", Ref: "U", Kind: "Local"},
		wire.Command{Op: "pocket", ID: "Q", Ref: "V", Kind: "Local"},
		wire.Command{Op: "deposit", ID: "W", Ref: "P", Amount: 150},
		wire.Command{Op: "corridor", ID: "R", Ref: "P", Key: "Q", Amount: 110, Tax: 1000},
		wire.Command{Op: "draft", ID: "W", Ref: "R", Amount: 105, Day: 1, Actor: "Maker"},
		wire.Command{Op: "amend", ID: "R", Amount: 110, Tax: 0})
	s.check("wire", "W", "R:105:11:1:Maker:-:-:draft")
	s.expect(wire.Command{Op: "reserve", ID: "W", Actor: "Maker", Key: "M"}, "separation", nil)
	s.apply(wire.Command{Op: "reserve", ID: "W", Key: "M", Actor: "Alice"})
	s.expect(wire.Command{Op: "amend", ID: "R", Amount: 100}, "exposure", nil)
	s.check("position", "P", "U:A:Local:open:150:116:0:0:34")
	s.check("position", "Q", "V:B:Local:open:0:0:105:0:0")
	return s
}

func (s *settlement) balances(a, b string) {
	s.t.Helper()
	s.expect(wire.Command{Op: "balance"}, "ok", map[string]string{"A": a, "B": b})
}

func (s *settlement) postedWire() {
	s.t.Helper()
	s.apply(wire.Command{Op: "advance", Day: 2}, wire.Command{Op: "suspend", ID: "P"}, wire.Command{Op: "stop", ID: "R"})
	s.lose = true
	s.expect(wire.Command{Op: "approve", ID: "W"}, "deferred", nil)
	s.registry.apply(wire.Command{Op: "revoke", ID: "M", Actor: "Owner"})
	s.apply(wire.Command{Op: "approve", ID: "W"}, wire.Command{Op: "submit", ID: "W"})
	s.switchOp, s.reply = "find", "unmatched"
	s.expect(wire.Command{Op: "locate", ID: "W"}, "unmatched", nil)
	s.switchOp, s.reply, s.lose = "commit", "ok", true
	s.expect(wire.Command{Op: "transmit", ID: "W"}, "deferred", nil)
	s.switchOp, s.record = "record", "P:Q:Local:105:11:committed"
	s.check("reconcile", "W", "committed")
	s.switchOp = "find"
	s.apply(wire.Command{Op: "locate", ID: "W"}, wire.Command{Op: "settle", ID: "W"})
	s.balances("34:0:0:0", "105:0:0:105")
	s.check("route", "R", "P:Q:110:0:stopped:0:11")
}

func TestRecallAndReconciliation(t *testing.T) {
	s := heldWire(t)
	s.postedWire()
	s.expect(wire.Command{Op: "dispute", ID: "W", Actor: "Alice"}, "separation", nil)
	s.apply(wire.Command{Op: "dispute", ID: "W", Actor: "Bob"}, wire.Command{Op: "recall", ID: "W"})
	s.switchOp, s.lose = "reverse", true
	s.expect(wire.Command{Op: "compensate", ID: "W"}, "deferred", nil)
	s.balances("34:0:0:0", "105:0:0:105")
	s.switchOp, s.record = "record", "P:Q:Local:105:11:reversed"
	s.check("reconcile", "W", "reversed")
	s.switchOp = "reverse"
	s.apply(wire.Command{Op: "compensate", ID: "W"})
	s.balances("139:0:0:0", "0:0:0:0")
	s.check("route", "R", "P:Q:110:0:stopped:0:11")
	for _, line := range []string{"P:Q:Local:105:0:reversed", "P:Q:Local:105:11:committed"} {
		s.switchOp, s.record = "record", line
		s.expect(wire.Command{Op: "reconcile", ID: "W"}, "mismatch", nil)
	}
}

func TestLostReceiptBindsRecipient(t *testing.T) {
	s := heldWire(t)
	s.postedWire()
	receive := wire.Command{Op: "accept", ID: "W", Actor: "Bob", Key: "N"}
	s.lose = true
	s.expect(receive, "deferred", nil)
	s.registry.expect(wire.Command{Op: "receipt", ID: "a/W", Key: "treasury"}, "ok", map[string]string{"a/W": "N:V:Bob:receive:105:1"})
	s.expect(wire.Command{Op: "accept", ID: "W", Actor: "Eve", Key: "N"}, "disputed", nil)
	s.apply(receive)
	s.balances("34:0:0:0", "105:0:0:0")
}

func TestReleaseWithoutSettlement(t *testing.T) {
	for _, outcome := range []string{"cancelled", "rejected"} {
		s := heldWire(t)
		if outcome == "cancelled" {
			s.lose = true
			s.expect(wire.Command{Op: "approve", ID: "W"}, "deferred", nil)
			s.apply(wire.Command{Op: "cancel", ID: "W"})
			s.switchOp, s.reply = "record", "missing"
			s.check("reconcile", "W", "absent")
		} else {
			s.switchOp, s.reply = "commit", "rejected"
			s.apply(wire.Command{Op: "approve", ID: "W"}, wire.Command{Op: "submit", ID: "W"}, wire.Command{Op: "transmit", ID: "W"})
		}
		s.check("wire", "W", "R:105:11:1:Maker:M:Alice:"+outcome)
		s.balances("150:0:0:0", "0:0:0:0")
		s.registry.check("usage", "U", "1:105:1")
	}
}
