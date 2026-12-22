package main

import (
	"bytes"
	"testing"

	"network/wire"
)

func TestSalesPeerRecoveryAndRestoration(t *testing.T) {
	var state, stock, orders []byte
	var expected wire.Command
	var lose bool
	calls := 0
	peer := func(service string, c wire.Command) wire.Result {
		t.Helper()
		calls++
		if c != expected {
			t.Fatalf("unexpected peer request %+v want %+v", c, expected)
		}
		var r wire.Result
		switch service {
		case "warehouse":
			stock, r = runWarehouse(stock, c, nil)
		case "merchant":
			orders, r = runMerchant(orders, c, nil)
		case "carrier":
			r.Code = "ok"
		default:
			t.Fatal(service)
		}
		if lose {
			return wire.Result{Code: "lost"}
		}
		return r
	}
	check := func(c wire.Command, want string) wire.Result {
		t.Helper()
		before := bytes.Clone(state)
		calls = 0
		var r wire.Result
		state, r = runSales(state, c, peer)
		if r.Code != want || calls > 1 || ((want != "ok" || r.Rows != nil) && !bytes.Equal(before, state)) {
			t.Fatalf("%+v got %+v calls=%d", c, r, calls)
		}
		return r
	}
	view := func(op, id, want string) {
		t.Helper()
		if r := check(wire.Command{Op: op, ID: id}, "ok"); r.Rows[id] != want {
			t.Fatalf("%s got %+v want %s", op, r, want)
		}
	}
	retry := func(op, id string, command wire.Command) {
		t.Helper()
		expected = command
		c := wire.Command{Op: op, ID: id}
		lose = true
		check(c, "deferred")
		lose = false
		check(c, "ok")
		if calls != 1 {
			t.Fatal("did not retry", op)
		}
		check(c, "ok")
		if calls != 0 {
			t.Fatal("duplicate peer call", op)
		}
	}
	stock, _ = runWarehouse(stock, wire.Command{Op: "site", ID: "s", Units: 1}, nil)
	stock, _ = runWarehouse(stock, wire.Command{Op: "receive", ID: "r", Site: "s", SKU: "x", Units: 1}, nil)
	for _, c := range []wire.Command{
		{Op: "customer", ID: "b", Amount: 100, Day: 1, Kind: "EUR"},
		{Op: "rate", ID: "fx", Kind: "EUR", Amount: 15000},
		{Op: "tariff", ID: "t", SKU: "x", Kind: "EUR", Amount: 14, Units: 1, Day: 2},
		{Op: "deal", ID: "d", Ref: "b", SKU: "x", Amount: 11, Units: 1, Day: 2},
		{Op: "promotion", ID: "p", SKU: "x", Kind: "EUR", Amount: 6, Tax: 5000, Day: 2},
		{Op: "quote", ID: "q", Ref: "b", Site: "s", SKU: "x", Key: "p", Units: 1, Day: 2, Tax: 5000},
		{Op: "quote", ID: "q2", Ref: "b", Site: "s", SKU: "x", Key: "p", Units: 1, Day: 2, Tax: 5000},
		{Op: "retire", ID: "t"},
		{Op: "sale", ID: "a", Ref: "q", Actor: "seller"},
	} {
		check(c, "ok")
	}
	view("offer", "q", "b:x:s:1:t:d:p:11:6:3:8:fx:12:2:won")
	next := wire.Command{Op: "sale", ID: "z", Ref: "q2", Actor: "seller"}
	check(next, "quota")
	retry("allocate", "a", wire.Command{Op: "reserve", ID: "S~a", Site: "s", SKU: "x", Units: 1})
	check(wire.Command{Op: "recall", ID: "a", Actor: "picker"}, "ok")
	check(wire.Command{Op: "pick", ID: "a", Actor: "picker"}, "conflict")
	retry("cancel", "a", wire.Command{Op: "cancel", ID: "S~a"})
	view("account", "b", "EUR:100:1:active:0:0:0")
	view("pool", "p", "x:EUR:6:5000:6:2")
	view("quota", "d", "b:x:11:1:1:2")
	check(next, "ok")
	retry("allocate", "z", wire.Command{Op: "reserve", ID: "S~z", Site: "s", SKU: "x", Units: 1})
	check(wire.Command{Op: "pick", ID: "z", Actor: "picker"}, "ok")
	retry("ship", "z", wire.Command{Op: "dispatch", ID: "S~z"})
	retry("route", "z", wire.Command{Op: "book", ID: "S~z", Ref: "b", Site: "s", Units: 1})
	retry("prove", "z", wire.Command{Op: "track", ID: "S~z"})
	retry("export", "z", wire.Command{Op: "order", ID: "S~z", SKU: "x", Units: 1, Amount: 8, Tax: 3})
	check(wire.Command{Op: "bill", ID: "i", Ref: "z", Actor: "clerk"}, "ok")
	view("progress", "z", "q2:seller:exported:picker:1:1:i")
	view("receivable", "i", "z:b:8:12:2:0:0:0:open")
}
