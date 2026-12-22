package finance_test

import (
	"testing"

	"network/group/finance"
	"network/wire"
)

// A single expectation makes an unexpected second call a test failure.
func (h *history) expect(service string, request wire.Command, result wire.Result) {
	h.t.Helper()
	if h.call != nil {
		h.t.Fatal("unissued peer call")
	}
	h.call = func(got string, c wire.Command) wire.Result {
		if h.call == nil || got != service || c != request {
			h.t.Fatalf("unexpected call %s %+v, want %s %+v", got, c, service, request)
		}
		h.call = nil
		return result
	}
}

func pending(t *testing.T) *history {
	h := &history{t: t, handler: finance.Treasury}
	for _, unit := range []string{"A", "B"} {
		h.expect("charter", wire.Command{Op: "unit", ID: unit}, wire.Result{Code: "ok", Rows: map[string]string{unit: "C" + unit + ":boss:100:active"}})
		h.ok(wire.Command{Op: "pocket", ID: "p" + unit, Ref: unit, Kind: "ach"})
	}
	h.ok(
		wire.Command{Op: "deposit", ID: "W", Ref: "pA", Amount: 100},
		wire.Command{Op: "corridor", ID: "R", Ref: "pA", Key: "pB", Amount: 50, Tax: 100},
		wire.Command{Op: "draft", ID: "W", Ref: "R", Actor: "maker", Amount: 50, Day: 1},
		wire.Command{Op: "amend", ID: "R", Amount: 50, Tax: 10000},
		wire.Command{Op: "reserve", ID: "W", Actor: "signer", Key: "M"},
	)
	h.step(wire.Command{Op: "amend", ID: "R", Amount: 49}, "exposure", nil)
	h.ok(wire.Command{Op: "advance", Day: 2}, wire.Command{Op: "suspend", ID: "pB"}, wire.Command{Op: "stop", ID: "R"})
	approval := wire.Command{Op: "sign", ID: "W", Ref: "M", Actor: "signer", Site: "A", Key: "treasury", Kind: "release", Amount: 50}
	h.expect("charter", approval, wire.Result{Code: "lost"})
	h.step(wire.Command{Op: "approve", ID: "W"}, "deferred", nil)
	h.expect("charter", approval, wire.Result{Code: "ok"})
	h.ok(wire.Command{Op: "approve", ID: "W"}, wire.Command{Op: "submit", ID: "W"})
	h.read("wire", "W", "R:50:1:1:maker:M:signer:pending")
	h.step(wire.Command{Op: "cancel", ID: "W"}, "conflict", nil)
	return h
}

func payment(op string) wire.Command {
	return wire.Command{Op: op, ID: "W", Ref: "pA", Key: "pB", Kind: "ach", Amount: 50, Tax: 1}
}

func (h *history) record(value string) {
	result := wire.Result{Code: "missing"}
	if value != "" {
		result = wire.Result{Code: "ok", Rows: map[string]string{"W": value}}
	}
	h.expect("switchboard", wire.Command{Op: "record", ID: "W"}, result)
}

func posted(t *testing.T) *history {
	h := pending(t)
	h.expect("switchboard", payment("commit"), wire.Result{Code: "lost"})
	h.step(wire.Command{Op: "transmit", ID: "W"}, "deferred", nil)
	h.record("pA:pB:ach:50:1:committed")
	h.read("reconcile", "W", "committed")
	h.expect("switchboard", payment("find"), wire.Result{Code: "ok"})
	h.ok(wire.Command{Op: "locate", ID: "W"}, wire.Command{Op: "settle", ID: "W"})
	h.step(wire.Command{Op: "balance"}, "ok", map[string]string{"CA": "49:0:0:0", "CB": "50:0:0:50"})
	h.step(wire.Command{Op: "accept", ID: "W", Actor: "maker", Key: "K"}, "separation", nil)
	return h
}

func TestRecallAcrossLostReply(t *testing.T) {
	h := posted(t)
	h.ok(wire.Command{Op: "dispute", ID: "W", Actor: "auditor"}, wire.Command{Op: "recall", ID: "W"})
	h.expect("switchboard", payment("reverse"), wire.Result{Code: "lost"})
	h.step(wire.Command{Op: "compensate", ID: "W"}, "deferred", nil)
	h.record("pA:pB:ach:50:1:reversed")
	h.read("reconcile", "W", "reversed")
	h.expect("switchboard", payment("reverse"), wire.Result{Code: "ok"})
	h.ok(wire.Command{Op: "compensate", ID: "W"})
	h.read("route", "R", "pA:pB:50:10000:stopped:0:1")
	h.step(wire.Command{Op: "balance"}, "ok", map[string]string{"CA": "99:0:0:0", "CB": "0:0:0:0"})
	h.record("pA:pB:ach:50:1:committed")
	h.step(wire.Command{Op: "reconcile", ID: "W"}, "mismatch", nil)
}

func TestReceivingMandateAcrossLostReply(t *testing.T) {
	h := posted(t)
	sign := wire.Command{Op: "sign", ID: "a/W", Ref: "K", Actor: "recipient", Site: "B", Key: "treasury", Kind: "receive", Amount: 50}
	accept := wire.Command{Op: "accept", ID: "W", Key: "K", Actor: "recipient"}
	h.expect("charter", sign, wire.Result{Code: "lost"})
	h.step(accept, "deferred", nil)
	other := sign
	other.Ref = "Z"
	h.expect("charter", other, wire.Result{Code: "disputed"})
	h.step(wire.Command{Op: "accept", ID: "W", Key: "Z", Actor: "recipient"}, "disputed", nil)
	h.expect("charter", sign, wire.Result{Code: "ok"})
	h.ok(accept)
	h.read("position", "pB", "B:CB:ach:suspended:50:0:0:0:50")
	h.step(accept, "conflict", nil)
}

func TestRejectedLookupUnwindsOnce(t *testing.T) {
	h := pending(t)
	h.record("")
	h.read("reconcile", "W", "absent")
	h.record("pA:pB:ach:50:2:committed")
	h.step(wire.Command{Op: "reconcile", ID: "W"}, "mismatch", nil)
	h.expect("switchboard", payment("find"), wire.Result{Code: "unmatched"})
	h.step(wire.Command{Op: "locate", ID: "W"}, "unmatched", nil)
	h.expect("switchboard", payment("commit"), wire.Result{Code: "offline"})
	h.step(wire.Command{Op: "transmit", ID: "W"}, "deferred", nil)
	h.expect("switchboard", payment("find"), wire.Result{Code: "rejected"})
	h.ok(wire.Command{Op: "locate", ID: "W"})
	h.step(wire.Command{Op: "locate", ID: "W"}, "conflict", nil)
	h.read("wire", "W", "R:50:1:1:maker:M:signer:rejected")
	h.step(wire.Command{Op: "balance"}, "ok", map[string]string{"CA": "100:0:0:0", "CB": "0:0:0:0"})
	h.record("")
	h.step(wire.Command{Op: "reconcile", ID: "W"}, "mismatch", nil)
}
