package main

import (
	"bytes"
	"testing"

	"network/wire"
)

// Use captured projections for read-only authorities, and real warehouse and
// merchant transactions so dropped replies exercise committed peer effects.
func TestAssuranceContainmentAndRelief(t *testing.T) {
	var state, stock, cash []byte
	stock, _ = runWarehouse(nil, wire.Command{Op: "site", ID: "s", Units: 2}, nil)
	stock, _ = runWarehouse(stock, wire.Command{Op: "receive", ID: "goods", Site: "s", SKU: "x", Units: 2}, nil)
	cash, _ = runMerchant(nil, wire.Command{Op: "fund", ID: "f", Amount: 80}, nil)
	trace := map[string]string{"j": "x:3:stocked:2:2", "k": "x:1:running:0:0", "m": "z:1:stocked:2:2"}
	projections := map[string]string{
		"service/bulletin/b":  "x:s:4:active:0",
		"service/device/v":    "S~sale:p:owner:1:2:active:0:100:-",
		"sales/progress/sale": "offer:a:exported:b:1:1:-",
		"sales/offer/offer":   "buyer:x:s:1:t:-:-:5:0:0:5:r:5:2:won",
		"service/case/t":      "v:owner:s:1:b:1:closed:technician:visit:3",
	}
	calls := 0
	lose := false
	peer := func(service string, c wire.Command) wire.Result {
		calls++
		var r wire.Result
		switch service {
		case "warehouse":
			if c.ID != "Q~h" {
				t.Fatal(c)
			}
			stock, r = runWarehouse(stock, c, nil)
		case "merchant":
			if c.ID != "Q~g" {
				t.Fatal(c)
			}
			cash, r = runMerchant(cash, c, nil)
		case "plant":
			if c.Op != "trace" || c.ID != "lot" {
				t.Fatal(c)
			}
			r = wire.Result{Code: "ok", Rows: trace}
		default:
			value, ok := projections[service+"/"+c.Op+"/"+c.ID]
			if !ok {
				t.Fatal(service, c)
			}
			r = wire.Result{Code: "ok", Rows: map[string]string{c.ID: value}}
		}
		if lose {
			if r.Code != "ok" {
				t.Fatal(r)
			}
			return wire.Result{Code: "lost"}
		}
		return r
	}
	run := func(c wire.Command, want string) map[string]string {
		t.Helper()
		calls = 0
		before := bytes.Clone(state)
		var r wire.Result
		state, r = runAssurance(state, c, peer)
		if r.Code != want || calls > 1 || ((want != "ok" || r.Rows != nil) && !bytes.Equal(before, state)) {
			t.Fatalf("%+v got %+v want %s, calls %d", c, r, want, calls)
		}
		return r.Rows
	}
	view := func(op, id, want string) {
		t.Helper()
		if got := run(wire.Command{Op: op, ID: id}, "ok")[id]; got != want {
			t.Fatalf("%s %s: %s want %s", op, id, got, want)
		}
	}
	retry := func(op, id string) {
		t.Helper()
		c := wire.Command{Op: op, ID: id}
		lose = true
		run(c, "deferred")
		lose = false
		run(c, "ok")
		run(c, "ok")
		if calls != 0 {
			t.Fatalf("%s repeated contact", op)
		}
	}
	incident := wire.Command{Op: "incident", ID: "i", Ref: "lot", SKU: "x", Kind: "critical", Actor: "r"}
	run(incident, "ok")
	trace["k"] = "x:1:stocked:3:3"
	scope := run(wire.Command{Op: "scope", ID: "i"}, "ok")
	if len(scope) != 2 || scope["j"] != "3:stocked:2:2" || scope["k"] != "1:running:0:0" {
		t.Fatal(scope)
	}
	incident.ID = "another"
	run(incident, "duplicate")
	if calls != 0 {
		t.Fatal("re-read lot")
	}
	run(wire.Command{Op: "authorize", ID: "i", Actor: "c", Day: 2, Amount: 100}, "ok")
	closeCase := wire.Command{Op: "close", ID: "i", Actor: "independent"}
	run(closeCase, "incomplete")
	run(wire.Command{Op: "hold", ID: "h", Ref: "i", Site: "s", Units: 1}, "ok")
	retry("isolate", "h")
	run(wire.Command{Op: "grade", ID: "h", Actor: "inspector", Kind: "release"}, "invalid")
	run(wire.Command{Op: "grade", ID: "h", Actor: "inspector", Kind: "destroy"}, "ok")
	retry("dispose", "h")
	_, inventory := runWarehouse(stock, wire.Command{Op: "stock", Site: "s", SKU: "x"}, nil)
	if inventory.Rows["x"] != "1:0:0:0:1:open" {
		t.Fatal(inventory)
	}
	run(wire.Command{Op: "alert", ID: "a", Ref: "i", Key: "b"}, "ok")
	run(wire.Command{Op: "notice", ID: "n", Ref: "a", Key: "v"}, "ok")
	run(wire.Command{Op: "hold", ID: "h2", Ref: "i", Site: "s", Units: 1}, "excess")
	run(wire.Command{Op: "screen", ID: "n"}, "ok")
	run(wire.Command{Op: "identify", ID: "n"}, "ok")
	escalate := wire.Command{Op: "escalate", ID: "n", Actor: "c"}
	run(wire.Command{Op: "advance", Day: 2}, "ok")
	run(escalate, "early")
	run(wire.Command{Op: "advance", Day: 4}, "ok")
	run(escalate, "ok")
	run(escalate, "duplicate")
	run(wire.Command{Op: "audit", ID: "snapshot", Ref: "i"}, "ok")
	run(closeCase, "pending")
	run(wire.Command{Op: "acknowledge", ID: "n", Actor: "owner"}, "ok")
	run(wire.Command{Op: "verify", ID: "n", Ref: "t"}, "ok")
	view("noticeview", "n", "a:v:owner:sale:offer:remedied:1:t:3")
	view("compliance", "i", "2:0:0:1:0:0:1:1:1")
	view("cost", "i", "0:0:0:0:100")
	run(closeCase, "incomplete")
	run(wire.Command{Op: "relief", ID: "g", Ref: "n", Actor: "c", Amount: 80}, "ok")
	run(wire.Command{Op: "approve", ID: "g", Actor: "owner"}, "forbidden")
	run(wire.Command{Op: "approve", ID: "g", Actor: "approver"}, "ok")
	retry("issue", "g")
	run(closeCase, "pending")
	settle := wire.Command{Op: "settle", ID: "g"}
	run(settle, "waiting")
	cash, _ = runMerchant(cash, wire.Command{Op: "authorize", ID: "Q~g", Actor: "treasurer"}, nil)
	cash, _ = runMerchant(cash, wire.Command{Op: "send", ID: "Q~g"}, func(string, wire.Command) wire.Result { return wire.Result{Code: "ok"} })
	run(settle, "ok")
	view("grant", "g", "n:80:paid:approver:1")
	view("cost", "i", "0:0:0:80:0")
	run(closeCase, "ok")
	view("case", "i", "lot:x:critical:r:closed:1:c:2:100:2")
	const historical = "i:4:active:2:0:0:1:0:1:0:1:1"
	view("evidence", "snapshot", historical+":0:0:0:0:0")
	if got := run(wire.Command{Op: "evidence", ID: "snapshot", Version: 1}, "ok")["snapshot"]; got != historical {
		t.Fatal(got)
	}
}
