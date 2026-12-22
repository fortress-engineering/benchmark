package main

import (
	"bytes"
	"testing"

	"network/wire"
)

func TestFleetCustodyRecoveryAndReconciliation(t *testing.T) {
	var state, inventory []byte
	warehouse := func(c wire.Command) wire.Result {
		var r wire.Result
		inventory, r = runWarehouse(inventory, c, nil)
		return r
	}
	for _, c := range []wire.Command{
		{Op: "site", ID: "A", Units: 4}, {Op: "site", ID: "B", Units: 4},
		{Op: "receive", ID: "s", Site: "A", SKU: "P", Units: 4},
	} {
		if r := warehouse(c); r.Code != "ok" {
			t.Fatal(c, r)
		}
	}
	var expected wire.Command
	var fault string
	calls := 0
	peer := func(service string, c wire.Command) wire.Result {
		calls++
		if service != "warehouse" || c != expected || calls > 1 {
			t.Fatal(service, c, calls)
		}
		if fault == "offline" {
			return wire.Result{Code: fault}
		}
		r := warehouse(c)
		if fault == "lost" {
			if r.Code != "ok" {
				t.Fatal(c, r)
			}
			return wire.Result{Code: fault}
		}
		return r
	}
	run := func(c wire.Command, want string) string {
		t.Helper()
		before := bytes.Clone(state)
		calls = 0
		var r wire.Result
		state, r = runFleet(state, c, peer)
		if r.Code != want || (want != "ok" || r.Rows != nil) && !bytes.Equal(before, state) {
			t.Fatal(c, r, want)
		}
		return r.Rows[c.ID]
	}
	check := func(c wire.Command, want string) {
		t.Helper()
		if got := run(c, "ok"); got != want {
			t.Fatalf("%+v got %s want %s", c, got, want)
		}
	}
	retry := func(op, id string, request wire.Command) {
		t.Helper()
		expected = request
		cmd := wire.Command{Op: op, ID: id}
		for _, mode := range []string{"offline", "lost", ""} {
			fault = mode
			want := "deferred"
			if mode == "" {
				want = "ok"
			}
			run(cmd, want)
			if calls != 1 {
				t.Fatal(cmd, mode, calls)
			}
		}
		expected = wire.Command{}
		run(cmd, "ok")
	}
	for _, c := range []wire.Command{
		{Op: "terminal", ID: "A", Kind: "cold", Units: 4},
		{Op: "terminal", ID: "B", Kind: "cold", Units: 3},
		{Op: "lane", ID: "L", Site: "A", Ref: "B", Day: 1, Amount: 1, Tax: 5},
		{Op: "vehicle", ID: "V", Kind: "cold", Units: 5, Amount: 2},
		{Op: "license", ID: "D", Kind: "local", Day: 2, Units: 5},
		{Op: "run", ID: "J", Ref: "L", Key: "V", Actor: "D", Day: 1},
		{Op: "freight", ID: "x", Ref: "J", SKU: "P", Kind: "cold", Units: 1, Amount: 1, Tax: 1, Day: 2},
		{Op: "cancel", ID: "x"},
		{Op: "freight", ID: "z", Ref: "J", SKU: "P", Kind: "dry", Units: 1, Amount: 2, Tax: 5, Day: 2},
		{Op: "freight", ID: "a", Ref: "J", SKU: "P", Kind: "cold", Units: 3, Amount: 1, Tax: 100, Day: 2},
	} {
		run(c, "ok")
	}
	for id, n := range map[string]int{"z": 1, "a": 3} {
		run(wire.Command{Op: "commit", ID: id}, "ok")
		run(wire.Command{Op: "cancel", ID: id}, "conflict")
		retry("reserve", id, wire.Command{Op: "reserve", ID: "W~" + id, Site: "A", SKU: "P", Units: n})
		retry("load", id, wire.Command{Op: "dispatch", ID: "W~" + id})
	}
	run(wire.Command{Op: "depart", ID: "J", Actor: "D"}, "ok")
	run(wire.Command{Op: "advance", Day: 3}, "ok")
	for i, day := range []int{1, 1, 3} {
		run(wire.Command{Op: "reading", ID: []string{"a", "b", "c"}[i], Ref: "J", Day: day, Amount: 19 + i}, "ok")
	}
	arrive := wire.Command{Op: "arrive", ID: "J", Actor: "R"}
	run(arrive, "gap")
	run(wire.Command{Op: "reading", ID: "d", Ref: "J", Day: 2, Amount: 80}, "ok")
	check(wire.Command{Op: "climate", ID: "J"}, "4:3:1:19:80")
	run(arrive, "ok")
	run(wire.Command{Op: "unload", ID: "a", Actor: "U", Units: 1}, "ok")
	check(wire.Command{Op: "cargo", ID: "a"}, "J:P:3:3:quarantined:1:0:3:U:-")
	run(wire.Command{Op: "test", ID: "a", Actor: "U", Kind: "salvage"}, "forbidden")
	run(wire.Command{Op: "test", ID: "a", Actor: "Q", Kind: "salvage"}, "ok")
	retry("receive", "a", wire.Command{Op: "receive", ID: "W~a", Site: "B", SKU: "P", Units: 2})
	if r := warehouse(wire.Command{Op: "stock", Site: "B", SKU: "P"}); r.Rows["P"] != "2:0:0:0:2:open" {
		t.Fatal(r)
	}
	unload := wire.Command{Op: "unload", ID: "z", Actor: "U", Units: 1}
	run(unload, "capacity")
	run(wire.Command{Op: "advance", Day: 4}, "ok")
	run(unload, "ok")
	run(wire.Command{Op: "finish", ID: "J"}, "ok")
	check(wire.Command{Op: "cost", ID: "a"}, "6:100:1:2:102")
	check(wire.Command{Op: "cost", ID: "z"}, "5:5:2:0:5")
	run(wire.Command{Op: "cost", ID: "x"}, "conflict")
	run(wire.Command{Op: "claim", ID: "C", Ref: "a", Actor: "Q", Amount: 2}, "ok")
	run(wire.Command{Op: "seal", ID: "S", Ref: "B"}, "ok")
	run(wire.Command{Op: "settle", ID: "C", Actor: "I", Amount: 80}, "ok")
	check(wire.Command{Op: "economics", ID: "J"}, "11:107:100:80:38")
	check(wire.Command{Op: "statement", ID: "S"}, "B:4:1:11:107:100:0:118")
	check(wire.Command{Op: "statement", ID: "S", Version: 1}, "B:4:1:11:107")
	check(wire.Command{Op: "trip", ID: "J", Version: 1}, "L:V:D:1:2:complete")
}
