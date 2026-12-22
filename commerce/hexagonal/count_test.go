package main

import (
	"bytes"
	"testing"

	"network/wire"
)

func TestCountReconciliation(t *testing.T) {
	var office, stock []byte
	warehouse := func(c wire.Command) wire.Result {
		next, r := runWarehouse(stock, c, nil)
		if r.Code != "ok" && !bytes.Equal(next, stock) {
			t.Fatal("failed warehouse write", c)
		}
		stock = next
		return r
	}
	lose := false
	peer := func(service string, c wire.Command) wire.Result {
		if service != "warehouse" {
			t.Fatal(service)
		}
		r := warehouse(c)
		if lose {
			if r.Code != "ok" {
				t.Fatal(r)
			}
			lose = false
			return wire.Result{Code: "lost"}
		}
		return r
	}
	step := func(c wire.Command, code string, expected ...string) {
		t.Helper()
		next, r := runCount(office, c, peer)
		if r.Code != code || (code != "ok" && !bytes.Equal(next, office)) ||
			(len(expected) > 0 && r.Rows[c.ID] != expected[0]) {
			t.Fatalf("%+v: %+v, want %s %v", c, r, code, expected)
		}
		office = next
	}
	warehouse(wire.Command{Op: "site", ID: "s", Units: 50})
	warehouse(wire.Command{Op: "receive", ID: "first", Site: "s", SKU: "X", Units: 20})
	step(wire.Command{Op: "policy", ID: "p", SKU: "X", Day: 6, Amount: 75, Units: 2, Tax: 1000}, "ok")
	step(wire.Command{Op: "register", ID: "l", Ref: "p", Site: "s"}, "ok")
	step(wire.Command{Op: "open", ID: "first", Ref: "l", Actor: "planner"}, "ok")
	step(wire.Command{Op: "zone", ID: "b", Ref: "first", Key: "one"}, "ok")
	step(wire.Command{Op: "observe", ID: "b", Actor: "a", Units: 18}, "ok")
	step(wire.Command{Op: "check", ID: "b", Actor: "a", Units: 18}, "forbidden")
	step(wire.Command{Op: "check", ID: "b", Actor: "c", Units: 19}, "ok")
	step(wire.Command{Op: "exposure", ID: "first"}, "ok", "1:1:1:0:0")
	step(wire.Command{Op: "submit", ID: "first", Actor: "planner"}, "pending")
	step(wire.Command{Op: "resolve", ID: "b", Actor: "d", Units: 17}, "ok")
	step(wire.Command{Op: "submit", ID: "first", Actor: "planner"}, "ok")
	step(wire.Command{Op: "investigate", ID: "first", Actor: "d", Kind: "loss"}, "forbidden")
	step(wire.Command{Op: "investigate", ID: "first", Actor: "e", Kind: "surplus"}, "mismatch")
	step(wire.Command{Op: "investigate", ID: "first", Actor: "e", Kind: "loss"}, "ok")
	step(wire.Command{Op: "approve", ID: "first", Actor: "e"}, "forbidden")
	step(wire.Command{Op: "approve", ID: "first", Actor: "boss"}, "ok")
	lose = true
	step(wire.Command{Op: "post", ID: "first"}, "deferred")
	step(wire.Command{Op: "abandon", ID: "first", Actor: "planner"}, "conflict")
	warehouse(wire.Command{Op: "receive", ID: "more", Site: "s", SKU: "X", Units: 3})
	step(wire.Command{Op: "advance", Day: 2}, "ok")
	step(wire.Command{Op: "post", ID: "first"}, "ok")
	step(wire.Command{Op: "classify", ID: "l"}, "ok", "s:X:8:-:1:0:3:0")
	if r := warehouse(wire.Command{Op: "adjustment", ID: "first"}); r.Rows["first"] != "s:X:20:0:17:boss" {
		t.Fatal(r)
	}

	step(wire.Command{Op: "open", ID: "second", Ref: "l", Actor: "planner"}, "ok")
	step(wire.Command{Op: "zone", ID: "z", Ref: "second", Key: "one"}, "ok")
	step(wire.Command{Op: "observe", ID: "z", Actor: "a", Units: 18}, "ok")
	step(wire.Command{Op: "check", ID: "z", Actor: "c", Units: 18}, "ok")
	step(wire.Command{Op: "submit", ID: "second", Actor: "planner"}, "ok")
	step(wire.Command{Op: "approve", ID: "second", Actor: "boss"}, "ok")
	warehouse(wire.Command{Op: "reserve", ID: "second", Site: "s", SKU: "X", Units: 2})
	step(wire.Command{Op: "post", ID: "second"}, "ok")
	step(wire.Command{Op: "sheet", ID: "second", Version: 1}, "ok", "l:planner:2:20:0:obsolete")
	if r := warehouse(wire.Command{Op: "adjustment", ID: "second"}); r.Code != "missing" {
		t.Fatal(r)
	}
	if r := warehouse(wire.Command{Op: "stock", Site: "s", SKU: "X"}); r.Rows["X"] != "20:2:0:0:30:open" {
		t.Fatal(r)
	}
	step(wire.Command{Op: "seal", ID: "close", Site: "s"}, "ok")
	step(wire.Command{Op: "abandon", ID: "second", Actor: "planner"}, "ok")
	step(wire.Command{Op: "report", ID: "close"}, "ok", "s:2:1:1:0:0:-225:225:225:0")
}
