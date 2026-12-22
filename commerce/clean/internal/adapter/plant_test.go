package adapter

import (
	"bytes"
	"network/wire"
	"testing"
)

func TestPlantRecoveryAndBooks(t *testing.T) {
	var plant, warehouse []byte
	for _, c := range []wire.Command{
		{Op: "site", ID: "site", Units: 20},
		{Op: "receive", ID: "purchase", Site: "site", SKU: "part", Units: 11},
	} {
		var r wire.Result
		warehouse, r = Warehouse(warehouse, c, nil)
		if r.Code != "ok" {
			t.Fatal(r)
		}
	}
	var expected wire.Command
	calls := 0
	peer := func(name string, c wire.Command) wire.Result {
		calls++
		if name != "warehouse" || c != expected || calls > 2 {
			t.Fatal(name, c, calls)
		}
		var r wire.Result
		warehouse, r = Warehouse(warehouse, c, nil)
		if calls == 1 {
			if r.Code != "ok" {
				t.Fatal(r)
			}
			return wire.Result{Code: "lost"}
		}
		return r
	}
	run := func(c wire.Command, code string) map[string]string {
		t.Helper()
		next, r := Plant(plant, c, peer)
		if r.Code != code || (code != "ok" || r.Rows != nil) && !bytes.Equal(next, plant) {
			t.Fatal(c, r, code)
		}
		plant = next
		return r.Rows
	}
	retry := func(op, id string, request wire.Command) {
		t.Helper()
		expected, calls = request, 0
		c := wire.Command{Op: op, ID: id}
		run(c, "deferred")
		run(c, "ok")
		run(c, "ok")
		if calls != 2 {
			t.Fatal(op, calls)
		}
	}
	for _, c := range []wire.Command{
		{Op: "recipe", ID: "rev", Actor: "author", SKU: "widget", Units: 2},
		{Op: "ingredient", ID: "line", Ref: "rev", SKU: "part", Units: 1, Amount: 5, Tax: 1},
		{Op: "approve", ID: "rev", Actor: "engineer"},
		{Op: "shift", ID: "shift", Site: "site", Actor: "team", Day: 1, Units: 20, Amount: 3},
		{Op: "plan", ID: "job", Ref: "rev", Key: "shift", Actor: "plan", Day: 1, Units: 10},
		{Op: "slip", ID: "draw", Ref: "job", Key: "line", Actor: "lot", Units: 11, Amount: 4},
	} {
		run(c, "ok")
	}
	run(wire.Command{Op: "scrapplan", ID: "job", Actor: "plan"}, "conflict")
	retry("secure", "draw", wire.Command{Op: "reserve", ID: "M~draw", Site: "site", SKU: "part", Units: 11})
	retry("consume", "draw", wire.Command{Op: "dispatch", ID: "M~draw"})
	for _, c := range []wire.Command{
		{Op: "start", ID: "job", Actor: "team"},
		{Op: "pause", ID: "job", Actor: "team", Kind: "tool"},
		{Op: "advance", Day: 4},
		{Op: "resume", ID: "job", Actor: "lead"},
		{Op: "finish", ID: "job", Actor: "team", Units: 10, Amount: 25},
		{Op: "books", ID: "before", Site: "site"},
		{Op: "sample", ID: "test", Ref: "job", Actor: "check", Units: 3},
		{Op: "verdict", ID: "job", Actor: "sign"},
	} {
		run(c, "ok")
	}
	retry("store", "job", wire.Command{Op: "receive", ID: "M~job", Site: "site", SKU: "widget", Units: 10})
	run(wire.Command{Op: "post", ID: "entry", Ref: "job", Actor: "audit"}, "ok")
	run(wire.Command{Op: "books", ID: "after", Site: "site"}, "ok")
	for _, tc := range []struct {
		op, id, key, want string
		version           int
	}{
		{"need", "job", "line", "part:11:11:11", 0},
		{"trace", "lot", "job", "widget:11:stocked:10:10", 0},
		{"sources", "job", "draw", "lot:part:11", 0},
		{"sheet", "job", "job", "rev:shift:10:1:plan:stocked", 1},
		{"disruption", "job", "job", "1:0:0:3", 0},
		{"variance", "job", "job", "115:-11:15:119:11:9:0:3", 0},
		{"entry", "entry", "entry", "job:4:audit:119:0:44:75", 0},
		{"report", "before", "before", "site:4:0:0:0:0:119", 0},
		{"report", "after", "after", "site:4:119:0:44:75", 1},
	} {
		got := run(wire.Command{Op: tc.op, ID: tc.id, Version: tc.version}, "ok")
		if got[tc.key] != tc.want {
			t.Fatal(tc, got)
		}
	}
}
