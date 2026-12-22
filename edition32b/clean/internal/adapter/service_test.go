package adapter

import (
	"bytes"
	"network/wire"
	"testing"
)

func TestServiceRecoveryAndSettlement(t *testing.T) {
	var state, warehouse []byte
	for _, c := range []wire.Command{
		{Op: "site", ID: "shop", Units: 10},
		{Op: "receive", ID: "purchase", Site: "shop", SKU: "part", Units: 5},
	} {
		var r wire.Result
		warehouse, r = Warehouse(warehouse, c, nil)
		if r.Code != "ok" {
			t.Fatal(r)
		}
	}
	lose := false
	remaining := "1"
	peer := func(name string, c wire.Command) wire.Result {
		var r wire.Result
		switch name {
		case "merchant":
			if c != (wire.Command{Op: "entitlement", ID: "S~sale"}) {
				t.Fatal(c)
			}
			r = wire.Result{Code: "ok", Rows: map[string]string{c.ID: "sku:1:" + remaining + ":100:0"}}
		case "warehouse":
			if c.ID != "R~line" {
				t.Fatal(c)
			}
			warehouse, r = Warehouse(warehouse, c, nil)
		case "carrier":
			if c.ID != "R~repair" || c.Op == "book" && (c.Site != "shop" || c.Ref != "device" || c.Units != 1) {
				t.Fatal(c)
			}
			r.Code = "ok"
		default:
			t.Fatal(name)
		}
		if lose {
			return wire.Result{Code: "lost"}
		}
		return r
	}
	run := func(c wire.Command, code string) string {
		t.Helper()
		next, r := Service(state, c, peer)
		if r.Code != code || (code != "ok" || r.Rows != nil) && !bytes.Equal(state, next) {
			t.Fatalf("%+v gave %+v, expected %s with consistent snapshot", c, r, code)
		}
		state = next
		return r.Rows[c.ID]
	}
	assertRow := func(op, id, want string, version int) {
		t.Helper()
		got := run(wire.Command{Op: op, ID: id, Version: version}, "ok")
		if got != want {
			t.Fatalf("%s %s got %s want %s", op, id, got, want)
		}
	}
	retry := func(c wire.Command) {
		t.Helper()
		lose = true
		run(c, "deferred")
		lose = false
		run(c, "ok")
		lose = true
		run(c, "ok")
		lose = false
	}
	run(wire.Command{Op: "policy", ID: "p", SKU: "sku", Amount: 500, Units: 2, Day: 20, Tax: 10}, "ok")
	run(wire.Command{Op: "enroll", ID: "device", Ref: "S~sale", Key: "p", Actor: "owner"}, "ok")
	ticket := wire.Command{Op: "ticket", ID: "repair", Ref: "device", Site: "shop", Actor: "owner"}
	remaining = "0"
	run(ticket, "review")
	remaining = "1"
	run(ticket, "ok")
	run(wire.Command{Op: "diagnose", ID: "repair", Actor: "diag", Kind: "failure", Amount: 100}, "ok")
	run(wire.Command{Op: "part", ID: "line", Ref: "repair", SKU: "part", Units: 3, Amount: 40}, "ok")
	run(wire.Command{Op: "consent", ID: "repair", Actor: "owner", Amount: 10}, "ok")
	run(wire.Command{Op: "bench", ID: "shift", Site: "shop", Actor: "tech", Day: 1, Units: 1}, "ok")
	run(wire.Command{Op: "schedule", ID: "repair", Ref: "shift"}, "ok")
	retry(wire.Command{Op: "reserve", ID: "line"})
	retry(wire.Command{Op: "install", ID: "line", Actor: "tech"})
	_, stock := Warehouse(warehouse, wire.Command{Op: "stock", Site: "shop", SKU: "part"}, nil)
	if stock.Rows["part"] != "2:0:0:0:8:open" {
		t.Fatal(stock)
	}
	run(wire.Command{Op: "complete", ID: "repair", Actor: "tech"}, "ok")
	run(wire.Command{Op: "payment", ID: "cash", Ref: "repair", Actor: "cashier", Amount: 10}, "ok")
	retry(wire.Command{Op: "release", ID: "repair"})
	retry(wire.Command{Op: "close", ID: "repair"})
	assertRow("device", "device", "S~sale:p:owner:1:21:active:1:290:-", 0)
	assertRow("case", "repair", "device:owner:shop:1:-:1:closed", 1)
	run(wire.Command{Op: "advance", Day: 31}, "ok")
	run(wire.Command{Op: "file", ID: "claim", Ref: "repair", Actor: "clerk"}, "ok")
	run(wire.Command{Op: "assess", ID: "claim", Amount: 120, Actor: "agent"}, "ok")
	run(wire.Command{Op: "snapshot", ID: "before", Site: "shop"}, "ok")
	assertRow("invoice", "repair", "220:210:10:0:0:0", 0)
	run(wire.Command{Op: "appeal", ID: "claim", Actor: "clerk"}, "ok")
	run(wire.Command{Op: "decide", ID: "claim", Actor: "agent", Amount: 180}, "forbidden")
	run(wire.Command{Op: "decide", ID: "claim", Actor: "judge", Amount: 180}, "ok")
	run(wire.Command{Op: "snapshot", ID: "after", Site: "shop"}, "ok")
	assertRow("invoice", "repair", "220:210:10:0:180:30", 0)
	assertRow("report", "before", "31:1:220:210:10:0:210:0:0", 0)
	assertRow("report", "after", "31:1:220:210:10:0:0:180:30", 0)
	assertRow("report", "after", "31:1:220:210:10:0", 1)
}
