package border_test

import (
	"testing"

	"network/group/border"
	"network/wire"
)

func TestChainOfCustody(t *testing.T) {
	customs := released(t)
	h := history{t: t, handle: border.Transit}
	observe := func(to string, c command) wire.Result {
		if to != "customs" {
			t.Fatalf("unexpected service %q", to)
		}
		_, r := border.Customs(customs.payload, c, nil)
		return r
	}
	batch := command{Op: "register", ID: "Bad", Ref: "L", SKU: "Y", Site: "S", Units: 8}
	h.check(batch, wire.Result{Code: "ok"}, observe)
	h.check(command{Op: "validate", ID: "Bad"}, wire.Result{Code: "mismatch"}, observe)
	batch.ID, batch.SKU = "B", "X"
	h.reject(batch, "duplicate")
	h.write(command{Op: "void", ID: "Bad"})
	h.check(batch, wire.Result{Code: "ok"}, observe)
	h.check(command{Op: "validate", ID: "B"}, wire.Result{Code: "ok"}, observe)
	h.check(command{Op: "admit", ID: "B"}, wire.Result{Code: "ok"}, observe)
	h.read(command{Op: "batch", ID: "B"}, "L:A:X:S:8:available:D:I:US:0:0")
	h.write(command{Op: "license", ID: "R", Kind: "FR", SKU: "X", Units: 7, Day: 2},
		command{Op: "carrier", ID: "V", Actor: "D", Amount: 7},
		command{Op: "book", ID: "J", Ref: "B", Key: "R", Actor: "S", Units: 4},
		command{Op: "book", ID: "K", Ref: "B", Key: "R", Actor: "S", Units: 3},
		command{Op: "assign", ID: "J", Ref: "V", Day: 1})
	h.reject(command{Op: "book", ID: "Q", Ref: "B", Key: "R", Actor: "S", Units: 1}, "quota")
	h.reject(command{Op: "assign", ID: "K", Ref: "V", Day: 1}, "busy")
	h.read(command{Op: "loss", ID: "J"}, "-:0:0:0:0")
	approve := command{Op: "approve", ID: "J", Ref: "M", Site: "U", Actor: "C"}
	sign := command{Op: "sign", ID: "J", Ref: "M", Site: "U", Actor: "C", Key: "transit", Kind: "ship", Amount: 4}
	h.retry(approve, "charter", sign, "ok")
	h.retry(command{Op: "reserve", ID: "J"}, "warehouse", command{Op: "reserve", ID: "T~J", Site: "S", SKU: "X", Units: 4}, "duplicate")
	h.write(command{Op: "recall", ID: "J"})
	h.retry(command{Op: "release", ID: "J"}, "warehouse", command{Op: "cancel", ID: "T~J"}, "conflict")
	h.read(command{Op: "authority", ID: "R"}, "FR:X:2:7:active:3:0")
	h.write(command{Op: "assign", ID: "K", Ref: "V", Day: 1}, command{Op: "ground", ID: "V"})
	approve.ID, sign.ID, sign.Amount = "K", "K", 3
	h.retry(approve, "charter", sign, "ok")
	h.write(command{Op: "revoke", ID: "R"}, command{Op: "advance", Day: 3})
	h.retry(command{Op: "reserve", ID: "K"}, "warehouse", command{Op: "reserve", ID: "T~K", Site: "S", SKU: "X", Units: 3}, "duplicate")
	h.write(command{Op: "depart", ID: "K"})
	h.retry(command{Op: "dispatch", ID: "K"}, "warehouse", command{Op: "dispatch", ID: "T~K"}, "conflict")
	h.read(command{Op: "authority", ID: "R"}, "FR:X:2:7:revoked:0:3")
	h.read(command{Op: "batch", ID: "B"}, "L:A:X:S:8:available:D:I:US:0:3")
	h.reject(command{Op: "receive", ID: "K", Actor: "D", Units: 4}, "separation")
	h.write(command{Op: "receive", ID: "K", Actor: "R", Units: 0}, command{Op: "survey", ID: "K", Actor: "S", Amount: 10},
		command{Op: "recover", ID: "K", Units: 1})
	h.reject(command{Op: "settle", ID: "K", Amount: 21}, "invalid")
	h.write(command{Op: "settle", ID: "K", Amount: 15})
	h.read(command{Op: "loss", ID: "K"}, "R:2:10:20:15")
	h.read(command{Op: "shipment", ID: "K", Version: 1}, "B:R:3:S:V:1:settled")
	h.read(command{Op: "shipment", ID: "K"}, "B:R:3:S:V:1:settled:3:1")
	h.check(command{Op: "arrivals", ID: "V"}, wire.Result{Code: "ok", Rows: map[string]string{"K": "3:2:1:2"}}, nil)
}
