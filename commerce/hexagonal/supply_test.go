package main

import (
	"bytes"
	"testing"

	"network/wire"
)

func TestSupplySettlementAcrossSnapshots(t *testing.T) {
	var state, warehouse, merchant []byte
	var calls int
	var lose bool
	peer := func(service string, c wire.Command) wire.Result {
		calls++
		var result wire.Result
		switch service {
		case "warehouse":
			warehouse, result = runWarehouse(warehouse, c, nil)
		case "merchant":
			merchant, result = runMerchant(merchant, c, nil)
		default:
			t.Fatal(service)
		}
		if lose {
			return wire.Result{Code: "lost"}
		}
		return result
	}
	check := func(c wire.Command, want string) wire.Result {
		t.Helper()
		before := bytes.Clone(state)
		calls = 0
		var r wire.Result
		state, r = runSupply(state, c, peer)
		if r.Code != want || calls > 1 || (want != "ok" && (!bytes.Equal(before, state) || r.Rows != nil)) {
			t.Fatalf("%+v: %+v calls=%d", c, r, calls)
		}
		return r
	}
	apply := func(c wire.Command) { t.Helper(); check(c, "ok") }
	view := func(op, id, want string) {
		t.Helper()
		if r := check(wire.Command{Op: op, ID: id}, "ok"); r.Rows[id] != want {
			t.Fatalf("%s: %+v", op, r)
		}
	}
	recoverReply := func(op, id string) {
		t.Helper()
		c := wire.Command{Op: op, ID: id}
		lose = true
		check(c, "deferred")
		lose = false
		apply(c)
		apply(c)
		if calls != 0 {
			t.Fatalf("repeated %s", op)
		}
	}
	peer("warehouse", wire.Command{Op: "site", ID: "s", Units: 2})
	peer("merchant", wire.Command{Op: "fund", ID: "d", Amount: 6})
	apply(wire.Command{Op: "supplier", ID: "v", Amount: 6, Day: 1, Kind: "import"})
	apply(wire.Command{Op: "terms", ID: "a", Ref: "v", SKU: "x", Amount: 2, Units: 1, Tax: 5000, Day: 3})
	apply(wire.Command{Op: "plan", ID: "plan", Site: "s", SKU: "x", Amount: 3})
	apply(wire.Command{Op: "survey", ID: "plan"})
	view("forecast", "plan", "s:x:0:3:0:2:1")
	apply(wire.Command{Op: "solicit", ID: "t", Ref: "plan", Actor: "buyer", Units: 2, Day: 2})
	apply(wire.Command{Op: "bid", ID: "q", Ref: "t", Key: "a", Amount: 2, Day: 3})
	apply(wire.Command{Op: "advance", Day: 3})
	apply(wire.Command{Op: "award", ID: "p", Ref: "t", Actor: "manager"})
	apply(wire.Command{Op: "revise", ID: "v", Amount: 6, Day: 60})
	apply(wire.Command{Op: "suspend", ID: "v"})
	apply(wire.Command{Op: "slot", ID: "w", Site: "s", Day: 3, Units: 2})
	for _, id := range []string{"i", "j"} {
		apply(wire.Command{Op: "book", ID: id, Ref: "p", Key: "w", Units: 1})
		apply(wire.Command{Op: "arrive", ID: id, Actor: "clerk"})
		apply(wire.Command{Op: "accept", ID: id, Actor: "checker"})
		recoverReply("putaway", id)
		apply(wire.Command{Op: "invoice", ID: id, Ref: id, Actor: "supplier", Amount: 100, Tax: 2})
	}
	apply(wire.Command{Op: "advance", Day: 5})
	view("aging", "v", "0:6:0:0:6")
	for _, id := range []string{"i", "j"} {
		apply(wire.Command{Op: "resolve", ID: id, Actor: "reviewer", Amount: 3, Tax: 1})
		check(wire.Command{Op: "approve", ID: id, Actor: "reviewer"}, "forbidden")
		apply(wire.Command{Op: "approve", ID: id, Actor: "finance"})
		recoverReply("remit", id)
		clear := wire.Command{Op: "clear", ID: id}
		check(clear, "waiting")
		payout := "P:" + id
		peer("merchant", wire.Command{Op: "authorize", ID: payout, Actor: "treasurer"})
		var r wire.Result
		merchant, r = runMerchant(merchant, wire.Command{Op: "send", ID: payout}, func(service string, c wire.Command) wire.Result {
			if service != "bank" || c.Amount != 3 || c.ID != payout {
				t.Fatal(c)
			}
			return wire.Result{Code: "ok"}
		})
		if r.Code != "ok" {
			t.Fatal(r)
		}
		apply(clear)
		apply(clear)
		if calls != 0 {
			t.Fatal("paid invoice contacted merchant again")
		}
		view("bill", id, id+":100:2:4:paid:supplier:reviewer:finance:5")
		if id == "i" {
			view("partner", "v", "import:suspended:6:60:6:3")
		}
	}
	view("partner", "v", "import:suspended:6:60:0:0")
	view("purchase", "p", "v:q:2:6:2:3:complete:2:2:2:2")
}
