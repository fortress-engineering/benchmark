package adapter

import (
	"bytes"
	"network/wire"
	"testing"
)

func TestFleetDeliveryRecovery(t *testing.T) {
	var state, warehouse []byte
	store := func(c wire.Command) wire.Result {
		var r wire.Result
		warehouse, r = Warehouse(warehouse, c, nil)
		return r
	}
	for _, c := range []wire.Command{{Op: "site", ID: "A", Units: 10}, {Op: "site", ID: "B", Units: 10}, {Op: "receive", ID: "P", Site: "A", SKU: "S", Units: 3}} {
		if r := store(c); r.Code != "ok" {
			t.Fatal(r)
		}
	}
	var peer wire.Call
	run := func(c wire.Command, code string) string {
		t.Helper()
		next, r := Fleet(state, c, peer)
		if r.Code != code || (code != "ok" || r.Rows != nil) && !bytes.Equal(state, next) {
			t.Fatalf("%+v returned %+v, expected %s and consistent state", c, r, code)
		}
		state = next
		return r.Rows[c.ID]
	}
	check := func(op, id, want string) {
		t.Helper()
		if got := run(wire.Command{Op: op, ID: id}, "ok"); got != want {
			t.Fatalf("%s: got %s want %s", op, got, want)
		}
	}
	recoverCall := func(op string, want wire.Command) {
		t.Helper()
		c := wire.Command{Op: op, ID: "C"}
		calls := 0
		peer = func(name string, req wire.Command) wire.Result {
			if name != "warehouse" || req != want {
				t.Fatal(name, req)
			}
			calls++
			if calls == 1 {
				return wire.Result{Code: "offline"}
			}
			r := store(req)
			if calls == 2 {
				if r.Code != "ok" {
					t.Fatal(r)
				}
				return wire.Result{Code: "lost"}
			}
			return r
		}
		run(c, "deferred")
		run(c, "deferred")
		run(c, "ok")
		peer = nil
		run(c, "ok")
		if calls != 3 {
			t.Fatal(calls)
		}
	}
	for _, c := range []wire.Command{
		{Op: "terminal", ID: "A", Kind: "cold", Units: 3},
		{Op: "terminal", ID: "B", Kind: "cold", Units: 3},
		{Op: "vehicle", ID: "V", Kind: "cold", Units: 6, Amount: 2},
		{Op: "license", ID: "D", Kind: "local", Day: 10, Units: 20},
		{Op: "lane", ID: "L", Site: "A", Ref: "B", Day: 1, Tax: 20, Amount: 3},
		{Op: "run", ID: "T", Ref: "L", Key: "V", Actor: "D", Day: 1},
		{Op: "freight", ID: "C", Ref: "T", SKU: "S", Kind: "cold", Units: 3, Amount: 2, Tax: 100, Day: 2},
		{Op: "commit", ID: "C"},
	} {
		run(c, "ok")
	}
	run(wire.Command{Op: "cancel", ID: "C"}, "conflict")
	recoverCall("reserve", wire.Command{Op: "reserve", ID: "W~C", Site: "A", SKU: "S", Units: 3})
	recoverCall("load", wire.Command{Op: "dispatch", ID: "W~C"})
	run(wire.Command{Op: "depart", ID: "T", Actor: "D"}, "ok")
	run(wire.Command{Op: "advance", Day: 3}, "ok")
	arrive := wire.Command{Op: "arrive", ID: "T", Actor: "R"}
	for i, id := range []string{"X", "Y", "Z"} {
		run(arrive, "gap")
		run(wire.Command{Op: "reading", ID: id, Ref: "T", Day: i + 1, Amount: 19 + i}, "ok")
	}
	run(arrive, "ok")
	check("climate", "T", "3:3:1:19:21")
	run(wire.Command{Op: "unload", ID: "C", Actor: "K", Units: 1}, "ok")
	check("cargo", "C", "T:S:3:6:quarantined:1:0:3:K:-")
	run(wire.Command{Op: "test", ID: "C", Kind: "salvage", Actor: "K"}, "forbidden")
	run(wire.Command{Op: "test", ID: "C", Kind: "salvage", Actor: "J"}, "ok")
	run(wire.Command{Op: "finish", ID: "T"}, "waiting")
	recoverCall("receive", wire.Command{Op: "receive", ID: "W~C", Site: "B", SKU: "S", Units: 2})
	run(wire.Command{Op: "finish", ID: "T"}, "ok")
	check("cost", "C", "43:100:1:2:102")
	run(wire.Command{Op: "claim", ID: "Q", Ref: "C", Actor: "K", Amount: 2}, "ok")
	run(wire.Command{Op: "seal", ID: "S", Ref: "B"}, "ok")
	run(wire.Command{Op: "settle", ID: "Q", Actor: "I", Amount: 80}, "ok")
	check("economics", "T", "43:102:100:80:65")
	check("statement", "S", "B:3:1:43:102:100:0:145")
	for site, want := range map[string]string{"A": "0:0:0:0:10:open", "B": "2:0:0:0:8:open"} {
		if got := store(wire.Command{Op: "stock", Site: site, SKU: "S"}).Rows["S"]; got != want {
			t.Fatal(site, got)
		}
	}
}
