package border_test

import (
	"testing"

	"network/group/border"
	"network/wire"
)

func assigned(t *testing.T) *history {
	h := &history{t: t, handle: border.Transit}
	register := command{Op: "register", ID: "mistake", Ref: "D", Units: 8, SKU: "S", Site: "W"}
	receipt := command{Op: "delivery", ID: "D"}
	delivered := wire.Result{Code: "ok", Rows: map[string]string{"D": "item:8:delivered"}}
	h.contact(register, "customs", receipt, wire.Result{Code: "ok", Rows: map[string]string{"D": "item:9:pending"}}, "waiting")
	h.contact(register, "customs", receipt, delivered, "ok")
	register.ID = "B"
	h.expect(register, "duplicate")
	h.ok(command{Op: "void", ID: "mistake"})
	h.contact(register, "customs", receipt, delivered, "ok")
	h.contact(command{Op: "validate", ID: "B"}, "customs", command{Op: "item", ID: "item"},
		wire.Result{Code: "ok", Rows: map[string]string{"item": "entry:S:8:1:stocked:schedule:0:0:8:0"}}, "ok")
	h.contact(command{Op: "admit", ID: "B"}, "customs", command{Op: "declaration", ID: "entry"},
		wire.Result{Code: "ok", Rows: map[string]string{"entry": "I:W:GB:closed:bond:0:0:0:0"}}, "ok")
	h.ok(command{Op: "license", ID: "L", Kind: "US", SKU: "S", Units: 7, Day: 2},
		command{Op: "carrier", ID: "C", Amount: 5, Actor: "driver"},
		command{Op: "book", ID: "A", Ref: "B", Key: "L", Units: 5, Actor: "sender"},
		command{Op: "assign", ID: "A", Ref: "C", Day: 1})
	h.run(command{Op: "arrivals", ID: "C"}, wire.Result{Code: "ok", Rows: map[string]string{}}, nil)
	return h
}

func TestFrozenApprovalAndShortShipment(t *testing.T) {
	h := assigned(t)
	extra := command{Op: "book", ID: "other", Ref: "B", Key: "L", Units: 4, Actor: "sender"}
	h.expect(extra, "shortage")
	extra.Units = 3
	h.expect(extra, "quota")
	extra.Units = 2
	h.ok(extra)
	h.expect(command{Op: "assign", ID: "other", Ref: "C", Day: 1}, "busy")
	h.ok(command{Op: "cancel", ID: "other"}, command{Op: "ground", ID: "C"})
	h.retry(command{Op: "approve", ID: "A", Ref: "M", Site: "U", Actor: "signer"}, "charter",
		command{Op: "sign", ID: "A", Ref: "M", Site: "U", Actor: "signer", Kind: "ship", Key: "transit", Amount: 5}, "ok")
	h.ok(command{Op: "revoke", ID: "L"}, command{Op: "advance", Day: 3})
	reserve := command{Op: "reserve", ID: "A"}
	request := command{Op: "reserve", ID: "T~A", Site: "W", SKU: "S", Units: 5}
	h.contact(reserve, "warehouse", request, wire.Result{Code: "shortage"}, "shortage")
	h.retry(reserve, "warehouse", request, "duplicate")
	h.ok(command{Op: "depart", ID: "A"})
	h.expect(command{Op: "recall", ID: "A"}, "conflict")
	h.retry(command{Op: "dispatch", ID: "A"}, "warehouse", command{Op: "dispatch", ID: "T~A"}, "conflict")
	h.read(command{Op: "batch", ID: "B"}, "D:item:S:W:8:available:entry:I:GB:0:5")
	h.read(command{Op: "authority", ID: "L"}, "US:S:2:7:revoked:0:5")
	h.read(command{Op: "loss", ID: "A"}, "-:0:0:0:0")
	h.expect(command{Op: "receive", ID: "A", Actor: "driver", Units: 6}, "separation")
	h.ok(command{Op: "receive", ID: "A", Actor: "receiver", Units: 2},
		command{Op: "survey", ID: "A", Actor: "sender", Amount: 100},
		command{Op: "recover", ID: "A", Units: 1})
	h.expect(command{Op: "settle", ID: "A", Amount: 201}, "invalid")
	h.ok(command{Op: "settle", ID: "A", Amount: 180})
	h.read(command{Op: "loss", ID: "A"}, "receiver:2:100:200:180")
	h.read(command{Op: "shipment", ID: "A", Version: 1}, "B:L:5:sender:C:1:settled")
	h.read(command{Op: "shipment", ID: "A"}, "B:L:5:sender:C:1:settled:3:3")
	h.run(command{Op: "arrivals", ID: "C"}, wire.Result{Code: "ok", Rows: map[string]string{"A": "3:2:3:2"}}, nil)
}

func TestReassignmentAfterLostSignatureAndRecall(t *testing.T) {
	h := assigned(t)
	approve := command{Op: "approve", ID: "A", Ref: "M", Site: "U", Actor: "signer"}
	sign := command{Op: "sign", ID: "A", Ref: "M", Site: "U", Actor: "signer", Kind: "ship", Key: "transit", Amount: 5}
	h.contact(approve, "charter", sign, wire.Result{Code: "lost"}, "deferred")
	h.ok(command{Op: "unassign", ID: "A"})
	h.read(command{Op: "shipment", ID: "A"}, "B:L:5:sender:-:0:planned:0:0")
	h.ok(command{Op: "assign", ID: "A", Ref: "C", Day: 2})
	h.expect(approve, "stale")
	h.ok(command{Op: "advance", Day: 2})
	h.contact(approve, "charter", sign, wire.Result{Code: "ok"}, "ok")
	h.contact(command{Op: "reserve", ID: "A"}, "warehouse", command{Op: "reserve", ID: "T~A", Site: "W", SKU: "S", Units: 5}, wire.Result{Code: "ok"}, "ok")
	h.ok(command{Op: "recall", ID: "A"})
	h.retry(command{Op: "release", ID: "A"}, "warehouse", command{Op: "cancel", ID: "T~A"}, "conflict")
	h.read(command{Op: "authority", ID: "L"}, "US:S:2:7:active:0:0")
	h.read(command{Op: "batch", ID: "B"}, "D:item:S:W:8:available:entry:I:GB:0:0")
}
