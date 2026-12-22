package main

import (
	"bytes"
	"testing"

	"network/wire"
)

func TestSubscriptionRecognitionAndReceiptRecovery(t *testing.T) {
	var state, orders, devices []byte
	orders, _ = runMerchant(nil, wire.Command{Op: "order", ID: "S~o", SKU: "x", Units: 1, Amount: 55}, nil)
	devices, _ = runService(nil, wire.Command{Op: "policy", ID: "p", SKU: "x", Amount: 12, Units: 1, Day: 1}, nil)
	merchant := func(to string, c wire.Command) wire.Result {
		if to != "merchant" {
			t.Fatal(to)
		}
		var r wire.Result
		orders, r = runMerchant(orders, c, nil)
		return r
	}
	devices, _ = runService(devices, wire.Command{Op: "enroll", ID: "v", Ref: "S~o", Key: "p", Actor: "a"}, merchant)
	var calls, funds int
	peer := func(to string, c wire.Command) wire.Result {
		calls++
		if to == "service" {
			_, r := runService(devices, c, nil)
			return r
		}
		r := merchant(to, c)
		if c.Op == "fund" {
			funds++
			if c != (wire.Command{Op: "fund", ID: "U~i", Amount: 130}) {
				t.Fatal(c)
			}
			if funds == 1 && r.Code == "ok" {
				return wire.Result{Code: "lost"}
			}
			if r.Code != "duplicate" {
				t.Fatal(r)
			}
		}
		return r
	}
	run := func(c wire.Command, want string) wire.Result {
		t.Helper()
		calls = 0
		before := bytes.Clone(state)
		var result wire.Result
		state, result = runSubscription(state, c, peer)
		if result.Code != want || calls > 1 || ((want != "ok" || result.Rows != nil) && !bytes.Equal(state, before)) {
			t.Fatalf("%+v got %+v, want %s, calls=%d", c, result, want, calls)
		}
		return result
	}
	view := func(c wire.Command, want string) {
		t.Helper()
		key := c.ID
		if c.Op == "wallet" {
			key = c.Actor
		}
		if got := run(c, "ok").Rows[key]; got != want {
			t.Fatalf("%+v got %s want %s", c, got, want)
		}
	}

	event := wire.Command{Op: "event", ID: "e", Ref: "s", Day: 2, Units: 6}
	for _, c := range []wire.Command{
		{Op: "plan", ID: "p", SKU: "x", Day: 3, Amount: 101, Units: 2, Tax: 1250},
		{Op: "band", ID: "b", Ref: "p", Units: 4, Amount: 5},
		{Op: "band", ID: "c", Ref: "p", Units: 7, Amount: 7},
		{Op: "seal", ID: "p"},
		{Op: "apply", ID: "s", Key: "p", Ref: "v", Actor: "a"},
		{Op: "advance", Day: 2},
		{Op: "activate", ID: "s"},
		event,
		{Op: "adjust", ID: "a", Ref: "e", Units: -2, Actor: "b"},
		{Op: "advance", Day: 5},
		{Op: "event", ID: "f", Ref: "s", Day: 3, Units: 3},
		{Op: "bill", ID: "i", Ref: "s"},
		event,
		{Op: "deposit", ID: "d", Actor: "a", Amount: 150},
		{Op: "pay", ID: "one", Ref: "i", Key: "d", Amount: 30},
		{Op: "dispute", ID: "q", Ref: "i", Actor: "a", Amount: 20},
		{Op: "advance", Day: 13},
	} {
		run(c, "ok")
	}
	view(wire.Command{Op: "wallet", Actor: "a"}, "150:30:120:114:114")
	view(wire.Command{Op: "reading", ID: "e"}, "s:1:2:6:4")
	pay := wire.Command{Op: "pay", ID: "two", Ref: "i", Key: "d", Amount: 100}
	run(pay, "conflict")
	run(wire.Command{Op: "resolve", ID: "q", Actor: "a", Amount: 14}, "forbidden")
	run(wire.Command{Op: "resolve", ID: "q", Actor: "b", Amount: 14}, "ok")
	run(pay, "ok")
	run(wire.Command{Op: "renew", ID: "s"}, "ok")
	view(wire.Command{Op: "contract", ID: "s"}, "v:S~o:a:active:p:-:0:2:13:15")
	view(wire.Command{Op: "invoice", ID: "i", Version: 1}, "s:1:2:4:7:144:12")
	for day, want := range map[int]string{1: "0:0:0:0:0", 2: "33:10:0:0:43", 3: "67:27:0:0:94", 4: "101:27:16:14:114"} {
		view(wire.Command{Op: "earned", ID: "i", Day: day}, want)
	}

	export := wire.Command{Op: "export", ID: "i"}
	run(export, "deferred")
	run(wire.Command{Op: "sealbook", ID: "before", Actor: "a"}, "ok")
	run(export, "ok")
	run(export, "ok")
	if calls != 0 || funds != 2 {
		t.Fatal(calls, funds)
	}
	run(wire.Command{Op: "sealbook", ID: "after", Actor: "a"}, "ok")
	view(wire.Command{Op: "report", ID: "before"}, "a:13:1:144:14:130:130:0:0")
	view(wire.Command{Op: "report", ID: "after"}, "a:13:1:144:14:130:0:130:0")
	view(wire.Command{Op: "report", ID: "after", Version: 1}, "a:13:1:144:14:130")
	if got := merchant("merchant", wire.Command{Op: "balance"}).Rows["cash"]; got != "130:0:130:0:0:1" {
		t.Fatal(got)
	}
}
