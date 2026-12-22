package adapter

import (
	"bytes"
	"network/wire"
	"testing"
)

func TestSalesLostAcknowledgmentsAndForeignSettlement(t *testing.T) {
	var office, warehouse, merchant []byte
	var calls int
	lose := false
	peer := func(service string, c wire.Command) wire.Result {
		t.Helper()
		calls++
		if calls > 1 || c.ID != "S~a" && c.ID != "S~b" {
			t.Fatalf("unexpected call %+v", c)
		}
		var r wire.Result
		switch service {
		case "warehouse":
			warehouse, r = Warehouse(warehouse, c, nil)
		case "merchant":
			merchant, r = Merchant(merchant, c, nil)
		case "carrier":
			if c != (wire.Command{Op: "book", ID: "S~b", Ref: "u", Site: "s", Units: 1}) && c != (wire.Command{Op: "track", ID: "S~b"}) {
				t.Fatal(c)
			}
			r.Code = "ok"
		default:
			t.Fatal(service)
		}
		if lose {
			if r.Code != "ok" {
				t.Fatal(c, r)
			}
			r.Code = "lost"
		}
		return r
	}
	step := func(c wire.Command, want string) {
		t.Helper()
		calls = 0
		next, r := Sales(office, c, peer)
		if r.Code != want || r.Rows != nil || want != "ok" && !bytes.Equal(office, next) {
			t.Fatalf("%+v: %v want %s", c, r, want)
		}
		office = next
	}
	ok := func(c wire.Command) { t.Helper(); step(c, "ok") }
	recoverStep := func(op, id string) {
		t.Helper()
		c := wire.Command{Op: op, ID: id}
		lose = true
		step(c, "deferred")
		lose = false
		ok(c)
		if calls != 1 {
			t.Fatal("no recovery", op)
		}
		ok(c)
		if calls != 0 {
			t.Fatal("redundant contact", op)
		}
	}
	view := func(op, id, want string) {
		t.Helper()
		next, r := Sales(office, wire.Command{Op: op, ID: id}, nil)
		if r.Code != "ok" || len(r.Rows) != 1 || r.Rows[id] != want || !bytes.Equal(next, office) {
			t.Fatalf("%s %s: %v want %s", op, id, r, want)
		}
	}
	warehouse, _ = Warehouse(nil, wire.Command{Op: "site", ID: "s", Units: 1}, nil)
	warehouse, _ = Warehouse(warehouse, wire.Command{Op: "receive", ID: "p", Site: "s", SKU: "k", Units: 1}, nil)

	ok(wire.Command{Op: "customer", ID: "u", Kind: "EUR", Amount: 12, Day: 1})
	ok(wire.Command{Op: "rate", ID: "r", Kind: "EUR", Amount: 15000})
	for _, id := range []string{"z", "x"} {
		ok(wire.Command{Op: "tariff", ID: id, Kind: "EUR", SKU: "k", Amount: 12, Units: 1, Day: 5})
		ok(wire.Command{Op: "deal", ID: id, Ref: "u", SKU: "k", Amount: 11, Units: 1, Day: 5})
	}
	ok(wire.Command{Op: "promotion", ID: "p", Kind: "EUR", SKU: "k", Amount: 6, Tax: 5000, Day: 5})
	for _, id := range []string{"a", "b"} {
		ok(wire.Command{Op: "quote", ID: id, Ref: "u", Site: "s", SKU: "k", Units: 1, Tax: 5000, Key: "p", Day: 5})
		view("offer", id, "u:k:s:1:x:x:p:11:6:3:8:r:12:5:open")
	}
	ok(wire.Command{Op: "retire", ID: "x"})
	ok(wire.Command{Op: "sale", ID: "a", Ref: "a", Actor: "seller"})
	second := wire.Command{Op: "sale", ID: "b", Ref: "b", Actor: "seller"}
	step(second, "quota")
	recoverStep("allocate", "a")
	ok(wire.Command{Op: "recall", ID: "a", Actor: "clerk"})
	step(wire.Command{Op: "ship", ID: "a"}, "conflict")
	recoverStep("cancel", "a")
	view("quota", "x", "u:k:11:1:1:5")
	view("pool", "p", "k:EUR:6:5000:6:5")
	ok(second)
	recoverStep("allocate", "b")
	ok(wire.Command{Op: "pick", ID: "b", Actor: "picker"})
	for _, op := range []string{"ship", "route", "prove", "export"} {
		recoverStep(op, "b")
	}
	_, order := Merchant(merchant, wire.Command{Op: "entitlement", ID: "S~b"}, nil)
	if order.Rows["S~b"] != "k:1:1:8:3" {
		t.Fatal(order)
	}
	ok(wire.Command{Op: "bill", ID: "i", Ref: "b", Actor: "billing"})
	ok(wire.Command{Op: "clock", Day: 33})
	view("age", "u", "0:0:12:0")
	ok(wire.Command{Op: "chase", ID: "c", Ref: "i", Day: 34, Actor: "collector"})
	ok(wire.Command{Op: "rate", ID: "new", Kind: "EUR", Amount: 12500})
	ok(wire.Command{Op: "deposit", ID: "d", Ref: "u", Amount: 11, Actor: "cash"})
	ok(wire.Command{Op: "statement", ID: "snap", Ref: "u"})
	for _, id := range []string{"first", "last"} {
		n := 1
		if id == "last" {
			n = 7
		}
		ok(wire.Command{Op: "apply", ID: id, Ref: "i", Key: "d", Units: n, Actor: "clerk"})
	}
	view("allocation", "first", "i:d:1:2:1:new:clerk")
	view("allocation", "last", "i:d:7:10:9:new:clerk")
	view("receivable", "i", "b:u:8:12:2:8:12:10:paid")
	view("account", "u", "EUR:12:1:active:0:0:-2")
	ok(wire.Command{Op: "review", ID: "c"})
	view("collection", "c", "i:34:12:collector:resolved")
	view("history", "snap", "u:33:12:12:0:11")
}
