package main

import (
	"bytes"
	"testing"

	"network/wire"
)

func TestPlantWarehouseRecoveryAndPosting(t *testing.T) {
	var state, inventory []byte
	for _, c := range []wire.Command{
		{Op: "site", ID: "site", Units: 201},
		{Op: "receive", ID: "stock", Site: "site", SKU: "in", Units: 201},
	} {
		var result wire.Result
		inventory, result = runWarehouse(inventory, c, nil)
		if result.Code != "ok" {
			t.Fatal(c, result)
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
		var result wire.Result
		inventory, result = runWarehouse(inventory, c, nil)
		if fault == "lost" {
			if result.Code != "ok" {
				t.Fatal(c, result)
			}
			return wire.Result{Code: fault}
		}
		return result
	}
	run := func(c wire.Command, want string) map[string]string {
		t.Helper()
		calls = 0
		before := bytes.Clone(state)
		var result wire.Result
		state, result = runPlant(state, c, peer)
		if result.Code != want || ((want != "ok" || result.Rows != nil) && !bytes.Equal(before, state)) {
			t.Fatalf("%+v gave %+v, expected %s and stable reads/errors", c, result, want)
		}
		return result.Rows
	}
	check := func(op, id, key, want string) {
		t.Helper()
		rows := run(wire.Command{Op: op, ID: id}, "ok")
		if rows[key] != want {
			t.Fatalf("%s returned %v, want %s", op, rows, want)
		}
	}
	retry := func(op, id string, request wire.Command) {
		t.Helper()
		expected = request
		cmd := wire.Command{Op: op, ID: id}
		for _, mode := range []string{"offline", "lost", ""} {
			fault = mode
			status := "deferred"
			if fault == "" {
				status = "ok"
			}
			run(cmd, status)
			if calls != 1 {
				t.Fatal(cmd, mode, calls)
			}
		}
		expected = wire.Command{}
		run(cmd, "ok")
		if calls != 0 {
			t.Fatal(cmd, "contact after acknowledgment")
		}
	}
	for _, c := range []wire.Command{
		{Op: "recipe", ID: "r", SKU: "out", Actor: "designer", Units: 2},
		{Op: "ingredient", ID: "i", Ref: "r", SKU: "in", Units: 1, Amount: 3, Tax: 1},
		{Op: "approve", ID: "r", Actor: "reviewer"},
		{Op: "shift", ID: "s", Site: "site", Actor: "team", Day: 2, Units: 400, Amount: 5},
		{Op: "plan", ID: "j", Ref: "r", Key: "s", Actor: "p", Day: 2, Units: 200},
		{Op: "slip", ID: "a", Ref: "j", Key: "i", Actor: "lot", Units: 200, Amount: 4},
		{Op: "slip", ID: "b", Ref: "j", Key: "i", Actor: "lot", Units: 1, Amount: 4},
	} {
		run(c, "ok")
	}
	run(wire.Command{Op: "scrapplan", ID: "j", Actor: "p"}, "conflict")
	retry("secure", "a", wire.Command{Op: "reserve", ID: "M~a", Site: "site", SKU: "in", Units: 200})
	run(wire.Command{Op: "consume", ID: "a"}, "early")
	run(wire.Command{Op: "advance", Day: 2}, "ok")
	retry("consume", "a", wire.Command{Op: "dispatch", ID: "M~a"})
	check("need", "j", "i", "in:201:201:200")
	run(wire.Command{Op: "start", ID: "j", Actor: "team"}, "materials")
	retry("secure", "b", wire.Command{Op: "reserve", ID: "M~b", Site: "site", SKU: "in", Units: 1})
	retry("consume", "b", wire.Command{Op: "dispatch", ID: "M~b"})
	check("sources", "j", "b", "lot:in:1")
	run(wire.Command{Op: "start", ID: "j", Actor: "team"}, "ok")
	run(wire.Command{Op: "pause", ID: "j", Actor: "team", Kind: "power"}, "ok")
	run(wire.Command{Op: "advance", Day: 5}, "ok")
	check("disruption", "j", "j", "0:0:1:3")
	run(wire.Command{Op: "resume", ID: "j", Actor: "other"}, "ok")
	run(wire.Command{Op: "finish", ID: "j", Actor: "team", Units: 197, Amount: 399}, "ok")
	check("variance", "j", "j", "2603:201:-5:2799:0:0:0:3")
	run(wire.Command{Op: "books", ID: "before", Site: "site"}, "ok")
	run(wire.Command{Op: "sample", ID: "first", Ref: "j", Actor: "inspector", Units: 49, Tax: 1}, "ok")
	run(wire.Command{Op: "verdict", ID: "j", Actor: "inspector"}, "forbidden")
	run(wire.Command{Op: "verdict", ID: "j", Actor: "q"}, "sample")
	run(wire.Command{Op: "sample", ID: "more", Ref: "j", Actor: "other", Units: 1}, "ok")
	run(wire.Command{Op: "verdict", ID: "j", Actor: "q"}, "ok")
	check("variance", "j", "j", "2603:201:-5:2799:14:55:0:3")
	retry("store", "j", wire.Command{Op: "receive", ID: "M~j", Site: "site", SKU: "out", Units: 196})
	check("trace", "lot", "j", "out:201:stocked:196:196")
	check("quality", "j", "j", "50:1:q:196:196")
	run(wire.Command{Op: "post", ID: "e", Ref: "j", Actor: "q"}, "forbidden")
	run(wire.Command{Op: "post", ID: "e", Ref: "j", Actor: "booker"}, "ok")
	check("entry", "e", "e", "j:5:booker:2799:0:804:1995")
	run(wire.Command{Op: "books", ID: "after", Site: "site"}, "ok")
	check("report", "before", "before", "site:5:0:0:0:0:2799")
	check("report", "after", "after", "site:5:2799:0:804:1995:0")
	if run(wire.Command{Op: "report", ID: "before", Version: 1}, "ok")["before"] != "site:5:0:0:0:0" {
		t.Fatal("legacy report")
	}
}
