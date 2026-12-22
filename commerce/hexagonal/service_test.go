package main

import (
	"bytes"
	"testing"

	"network/wire"
)

func TestRepairRecoveryAndSettlement(t *testing.T) {
	var state, orders, stock []byte
	orders, _ = runMerchant(nil, wire.Command{Op: "order", ID: "S~o", SKU: "x", Units: 1, Amount: 90}, nil)
	stock, _ = runWarehouse(nil, wire.Command{Op: "site", ID: "s", Units: 2}, nil)
	stock, _ = runWarehouse(stock, wire.Command{Op: "receive", ID: "p", Site: "s", SKU: "y", Units: 2}, nil)
	lost := false
	calls := 0
	peer := func(to string, c wire.Command) wire.Result {
		calls++
		var r wire.Result
		switch to {
		case "merchant":
			if c != (wire.Command{Op: "entitlement", ID: "S~o"}) {
				t.Fatal(c)
			}
			orders, r = runMerchant(orders, c, nil)
		case "warehouse":
			if c.ID != "R~p" {
				t.Fatal(c)
			}
			stock, r = runWarehouse(stock, c, nil)
		case "carrier":
			if c != (wire.Command{Op: "book", ID: "R~t", Ref: "v", Site: "s", Units: 1}) && c != (wire.Command{Op: "track", ID: "R~t"}) {
				t.Fatal(c)
			}
			r.Code = "ok"
		default:
			t.Fatal(to)
		}
		if lost {
			return wire.Result{Code: "lost"}
		}
		return r
	}
	run := func(c wire.Command, want string) wire.Result {
		t.Helper()
		before := bytes.Clone(state)
		calls = 0
		var r wire.Result
		state, r = runService(state, c, peer)
		if r.Code != want || calls > 1 || ((r.Rows != nil || want != "ok") && !bytes.Equal(before, state)) {
			t.Fatalf("%+v returned %+v calls=%d", c, r, calls)
		}
		return r
	}
	view := func(op, id string, version int, want string) {
		t.Helper()
		r := run(wire.Command{Op: op, ID: id, Version: version}, "ok")
		if r.Rows[id] != want {
			t.Fatalf("%s got %v want %s", op, r, want)
		}
	}
	retry := func(c wire.Command) {
		t.Helper()
		lost = true
		run(c, "deferred")
		lost = false
		run(c, "ok")
		if calls != 1 {
			t.Fatal("missing retry", c)
		}
		run(c, "ok")
		if calls != 0 {
			t.Fatal("redundant call", c)
		}
	}
	for _, c := range []wire.Command{
		{Op: "policy", ID: "p", SKU: "x", Units: 1, Day: 1, Amount: 20, Tax: 5},
		{Op: "enroll", ID: "v", Key: "p", Ref: "S~o", Actor: "a"},
		{Op: "ticket", ID: "t", Ref: "v", Site: "s", Actor: "a"},
		{Op: "diagnose", ID: "t", Kind: "wear", Actor: "b", Amount: 10},
		{Op: "part", ID: "p", Ref: "t", SKU: "y", Units: 2, Amount: 6},
		{Op: "consent", ID: "t", Actor: "a", Amount: 5},
		{Op: "bench", ID: "b", Day: 1, Site: "s", Actor: "c", Units: 2},
		{Op: "schedule", ID: "t", Ref: "b"},
	} {
		run(c, "ok")
	}
	retry(wire.Command{Op: "reserve", ID: "p"})
	run(wire.Command{Op: "complete", ID: "t", Actor: "c"}, "parts")
	retry(wire.Command{Op: "install", ID: "p", Actor: "c"})
	run(wire.Command{Op: "complete", ID: "t", Actor: "c"}, "ok")
	run(wire.Command{Op: "release", ID: "t"}, "balance")
	run(wire.Command{Op: "payment", ID: "paid", Ref: "t", Amount: 5, Actor: "d"}, "ok")
	retry(wire.Command{Op: "release", ID: "t"})
	retry(wire.Command{Op: "close", ID: "t"})
	view("case", "t", 1, "v:a:s:1:-:1:closed")
	view("device", "v", 0, "S~o:p:a:1:2:active:1:3:-")
	run(wire.Command{Op: "file", ID: "f", Ref: "t", Actor: "d"}, "ok")
	run(wire.Command{Op: "assess", ID: "f", Actor: "e", Amount: 4}, "ok")
	view("invoice", "t", 0, "22:17:5:0:0:0")
	run(wire.Command{Op: "snapshot", ID: "before", Site: "s"}, "ok")
	run(wire.Command{Op: "appeal", ID: "f", Actor: "d"}, "ok")
	run(wire.Command{Op: "decide", ID: "f", Actor: "e", Amount: 10}, "forbidden")
	run(wire.Command{Op: "decide", ID: "f", Actor: "g", Amount: 3}, "invalid")
	run(wire.Command{Op: "decide", ID: "f", Actor: "g", Amount: 10}, "ok")
	run(wire.Command{Op: "snapshot", ID: "after", Site: "s"}, "ok")
	view("report", "before", 0, "1:1:22:17:5:0:17:0:0")
	view("report", "after", 0, "1:1:22:17:5:0:0:10:7")
	view("report", "after", 1, "1:1:22:17:5:0")
	run(wire.Command{Op: "ticket", ID: "next", Ref: "v", Site: "s", Actor: "a"}, "ok")
	view("case", "next", 0, "v:a:s:1:-:0:open:-:-:0")
	view("estimate", "t", 0, "22:17:5")
}
