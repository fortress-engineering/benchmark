package main

import (
	"bytes"
	"testing"

	"network/wire"
)

func TestRentalLostAcknowledgmentsAndLateBilling(t *testing.T) {
	var state, stock, cash []byte
	for _, c := range []wire.Command{
		{Op: "site", ID: "s", Units: 3},
		{Op: "receive", ID: "a", Site: "s", SKU: "x", Units: 1},
		{Op: "receive", ID: "p", Site: "s", SKU: "part", Units: 2},
	} {
		var reply wire.Result
		stock, reply = runWarehouse(stock, c, nil)
		if reply.Code != "ok" {
			t.Fatal(c, reply)
		}
	}
	calls := 0
	lose := false
	peer := func(service string, c wire.Command) wire.Result {
		calls++
		var result wire.Result
		switch service {
		case "sales":
			if c.Op != "account" || c.ID != "buyer" {
				t.Fatal(c)
			}
			return wire.Result{Code: "ok", Rows: map[string]string{"buyer": "EUR:10:1:active:0:0:0"}}
		case "warehouse":
			if c.ID != "L~a" && c.ID != "L~P~a" {
				t.Fatal(c)
			}
			stock, result = runWarehouse(stock, c, nil)
		case "merchant":
			if c != (wire.Command{Op: "fund", ID: "L~b", Amount: 97}) {
				t.Fatal(c)
			}
			cash, result = runMerchant(cash, c, nil)
		default:
			t.Fatal(service)
		}
		if lose && result.Code == "ok" {
			return wire.Result{Code: "lost"}
		}
		return result
	}
	run := func(c wire.Command, want string) map[string]string {
		t.Helper()
		before := bytes.Clone(state)
		calls = 0
		var result wire.Result
		state, result = runRental(state, c, peer)
		if result.Code != want || calls > 1 || ((want != "ok" || result.Rows != nil) && !bytes.Equal(before, state)) {
			t.Fatalf("%+v: got %+v want %s calls %d", c, result, want, calls)
		}
		return result.Rows
	}
	recoverPeer := func(c wire.Command) {
		t.Helper()
		lose = true
		run(c, "deferred")
		lose = false
		run(c, "ok")
		if calls != 1 {
			t.Fatal(c)
		}
		run(c, "ok")
		if calls != 0 {
			t.Fatal(c)
		}
	}
	view := func(c wire.Command, key, want string) {
		t.Helper()
		if got := run(c, "ok")[key]; got != want {
			t.Fatalf("%+v got %q want %q", c, got, want)
		}
	}

	run(wire.Command{Op: "class", ID: "c", SKU: "x", Amount: 101, Tax: 10, Units: 10, Day: 10}, "ok")
	run(wire.Command{Op: "acquire", ID: "a", Ref: "c", Site: "s", Actor: "keeper"}, "ok")
	recoverPeer(wire.Command{Op: "reserve", ID: "a"})
	recoverPeer(wire.Command{Op: "commission", ID: "a"})
	for _, c := range []wire.Command{
		{Op: "rate", ID: "t", Ref: "c", Amount: 10, Units: 2, Tax: 3},
		{Op: "renter", ID: "r", Ref: "buyer", Amount: 100, Day: 10},
		{Op: "deposit", ID: "d", Ref: "r", Amount: 35},
		{Op: "book", ID: "b", Ref: "a", Key: "t", Actor: "r", Day: 1, Units: 2},
		{Op: "extend", ID: "b", Units: 1},
		{Op: "advance", Day: 2},
		{Op: "pickup", ID: "b", Actor: "r"},
		{Op: "advance", Day: 5},
	} {
		run(c, "ok")
	}
	run(wire.Command{Op: "extend", ID: "b"}, "late")
	run(wire.Command{Op: "return", ID: "b", Actor: "keeper", Units: 10}, "ok")
	view(wire.Command{Op: "asset", ID: "a"}, "a", "c:s:keeper:awaiting:1:1:10:0")
	view(wire.Command{Op: "wallet", ID: "r"}, "r", "buyer:10:100:35:30:5:0")
	run(wire.Command{Op: "advance", Day: 6}, "ok")
	run(wire.Command{Op: "assess", ID: "b", Actor: "ins", Kind: "damage", Amount: 15}, "ok")
	view(wire.Command{Op: "invoice", ID: "b", Version: 1}, "b", "30:40:12:15:97:30")
	view(wire.Command{Op: "invoice", ID: "b"}, "b", "30:40:12:15:97:30:0:67")
	view(wire.Command{Op: "wallet", ID: "r"}, "r", "buyer:10:100:5:0:5:67")
	run(wire.Command{Op: "settle", ID: "b"}, "balance")
	run(wire.Command{Op: "work", ID: "a", Ref: "a", Actor: "tech", SKU: "part", Units: 2, Amount: 7}, "ok")
	recoverPeer(wire.Command{Op: "secure", ID: "a"})
	recoverPeer(wire.Command{Op: "install", ID: "a", Actor: "tech"})
	run(wire.Command{Op: "certify", ID: "a", Actor: "ins", Kind: "fail"}, "ok")
	run(wire.Command{Op: "snapshot", ID: "before", Site: "s"}, "ok")
	run(wire.Command{Op: "retire", ID: "a", Actor: "manager", Amount: 50}, "ok")
	run(wire.Command{Op: "advance", Day: 15}, "ok")
	view(wire.Command{Op: "lien", ID: "r"}, "b", "67:10")
	view(wire.Command{Op: "capital", ID: "before"}, "before", "s:6:1:101:45:56:0")
	view(wire.Command{Op: "value", ID: "a", Day: 4}, "a", "101:27:74:0:0")
	view(wire.Command{Op: "value", ID: "a", Day: 15}, "a", "101:45:56:50:-6")
	run(wire.Command{Op: "pay", ID: "p", Ref: "b", Actor: "r", Amount: 67}, "ok")
	recoverPeer(wire.Command{Op: "settle", ID: "b"})
	view(wire.Command{Op: "performance", ID: "a"}, "a", "97:97:97:7:45:45")
	if _, balance := runMerchant(cash, wire.Command{Op: "balance"}, nil); balance.Rows["cash"] != "97:0:97:0:0:1" {
		t.Fatal(balance)
	}
}
