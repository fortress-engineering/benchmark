package main

import (
	"bytes"
	"network/wire"
	"testing"
)

func TestSalesCommitmentAndSettlement(t *testing.T) {
	type cmd = wire.Command
	var state, warehouseState, merchantState []byte
	var booked bool
	var calls int
	var lose bool
	peer := func(service string, c cmd) wire.Result {
		calls++
		if c.ID != "S~A" && c.ID != "S~B" {
			t.Fatal("unexpected instruction", c)
		}
		var result wire.Result
		switch service {
		case "warehouse":
			warehouseState, result = warehouse(warehouseState, c, nil)
		case "merchant":
			merchantState, result = merchant(merchantState, c, nil)
		case "carrier":
			switch c.Op {
			case "book":
				if c != (cmd{Op: "book", ID: "S~B", Ref: "C", Site: "S", Units: 3}) {
					t.Fatal(c)
				}
				booked = true
			case "track":
				if !booked {
					t.Fatal("not booked")
				}
			default:
				t.Fatal(c)
			}
			result.Code = "ok"
		default:
			t.Fatal(service)
		}
		if lose {
			if result.Code != "ok" {
				t.Fatal("peer failed before loss", c, result)
			}
			return wire.Result{Code: "lost"}
		}
		return result
	}
	run := func(c cmd, want string) {
		t.Helper()
		next, r := sales(state, c, peer)
		if r.Code != want || r.Rows != nil || want != "ok" && !bytes.Equal(state, next) {
			t.Fatalf("%+v got %+v want %s", c, r, want)
		}
		state = next
	}
	ok := func(c cmd) { t.Helper(); run(c, "ok") }
	check := func(op, id, want string) {
		t.Helper()
		next, r := sales(state, cmd{Op: op, ID: id}, nil)
		if !bytes.Equal(state, next) || r.Code != "ok" || len(r.Rows) != 1 || r.Rows[id] != want {
			t.Fatalf("%s %s got %+v want %s", op, id, r, want)
		}
	}
	retry := func(op, id string) {
		t.Helper()
		c := cmd{Op: op, ID: id}
		before := calls
		lose = true
		run(c, "deferred")
		lose = false
		ok(c)
		ok(c)
		if calls-before != 2 {
			t.Fatal("unexpected contact count", c, calls-before)
		}
	}
	for _, c := range []cmd{{Op: "site", ID: "S", Units: 3}, {Op: "receive", ID: "Inbound", Site: "S", SKU: "K", Units: 3}} {
		var r wire.Result
		warehouseState, r = warehouse(warehouseState, c, nil)
		if r.Code != "ok" {
			t.Fatal(c, r)
		}
	}
	ok(cmd{Op: "customer", ID: "C", Kind: "EUR", Amount: 3, Day: 1})
	ok(cmd{Op: "rate", ID: "OLD", Kind: "EUR", Amount: 7000})
	for _, id := range []string{"Z", "D"} {
		ok(cmd{Op: "tariff", ID: id, SKU: "K", Kind: "EUR", Amount: 4, Units: 1, Day: 10})
		ok(cmd{Op: "deal", ID: id, SKU: "K", Ref: "C", Amount: 3, Units: 3, Day: 10})
	}
	ok(cmd{Op: "promotion", ID: "P", SKU: "K", Kind: "EUR", Amount: 5, Tax: 5000, Day: 10})
	for _, id := range []string{"Q", "R"} {
		ok(cmd{Op: "quote", ID: id, Ref: "C", SKU: "K", Key: "P", Units: 3, Tax: 1250, Site: "S", Day: 10})
	}
	check("offer", "Q", "C:K:S:3:D:D:P:9:5:1:5:OLD:4:10:open")
	ok(cmd{Op: "retire", ID: "D"})
	ok(cmd{Op: "rate", ID: "NOW", Kind: "EUR", Amount: 15000})
	a := cmd{Op: "sale", ID: "A", Ref: "Q", Actor: "Seller"}
	b := cmd{Op: "sale", ID: "B", Ref: "R", Actor: "Seller"}
	run(a, "credit")
	check("pool", "P", "K:EUR:5:5000:5:10")
	ok(cmd{Op: "limit", ID: "C", Amount: 4})
	ok(a)
	run(b, "quota")
	run(cmd{Op: "limit", ID: "C", Amount: 3}, "exposure")
	retry("allocate", "A")
	ok(cmd{Op: "recall", ID: "A", Actor: "Manager"})
	run(cmd{Op: "pick", ID: "A", Actor: "Picker"}, "conflict")
	retry("cancel", "A")
	check("quota", "D", "C:K:3:3:3:10")
	check("pool", "P", "K:EUR:5:5000:5:10")
	ok(b)
	ok(cmd{Op: "block", ID: "C"})
	retry("allocate", "B")
	ok(cmd{Op: "pick", ID: "B", Actor: "Picker"})
	run(cmd{Op: "recall", ID: "B", Actor: "Manager"}, "conflict")
	for _, op := range []string{"ship", "route", "prove", "export"} {
		retry(op, "B")
	}
	_, imported := merchant(merchantState, cmd{Op: "entitlement", ID: "S~B"}, nil)
	if imported.Rows["S~B"] != "K:3:3:5:1" {
		t.Fatal(imported)
	}
	ok(cmd{Op: "bill", ID: "I", Ref: "B", Actor: "Issuer"})
	check("progress", "B", "R:Seller:exported:Picker:1:1:I")
	ok(cmd{Op: "deposit", ID: "T", Ref: "C", Amount: 10, Actor: "Cashier"})
	ok(cmd{Op: "clock", Day: 3})
	ok(cmd{Op: "statement", ID: "H", Ref: "C"})
	ok(cmd{Op: "chase", ID: "J", Ref: "I", Day: 4, Actor: "Clerk"})
	for _, id := range []string{"First", "Second"} {
		ok(cmd{Op: "apply", ID: id, Ref: "I", Key: "T", Units: 1, Actor: "Clerk"})
	}
	run(cmd{Op: "apply", ID: "Third", Ref: "I", Key: "T", Units: 1, Actor: "Clerk"}, "dust")
	ok(cmd{Op: "apply", ID: "Third", Ref: "I", Key: "T", Units: 2, Actor: "Clerk"})
	check("allocation", "Third", "I:T:2:1:3:NOW:Clerk")
	check("age", "C", "0:1:0:0")
	ok(cmd{Op: "apply", ID: "Last", Ref: "I", Key: "T", Units: 1, Actor: "Clerk"})
	ok(cmd{Op: "review", ID: "J"})
	check("collection", "J", "I:4:4:Clerk:resolved")
	check("receipt", "T", "C:Cashier:10:1")
	check("receivable", "I", "B:C:5:4:2:5:4:9:paid")
	check("account", "C", "EUR:4:1:blocked:0:0:5")
	check("history", "H", "C:3:4:4:0:10")
}
