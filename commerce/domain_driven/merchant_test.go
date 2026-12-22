package main

import (
	"bytes"
	"network/wire"
	"testing"
)

func TestRecoveryAcrossCustodyAndClearing(t *testing.T) {
	var m, w []byte
	var lose bool
	bankCommitted := false
	peer := func(service string, c wire.Command) wire.Result {
		var r wire.Result
		switch service {
		case "warehouse":
			w, r = warehouse(w, c, nil)
		case "carrier":
			if c != (wire.Command{Op: "book", ID: "p", Ref: "r", Site: "s", Units: 2}) && c != (wire.Command{Op: "track", ID: "p"}) {
				t.Fatal(c)
			}
			r.Code = "ok"
		case "bank":
			if c.ID != "t" || c.Kind != "refund" || c.Amount != 6 {
				t.Fatal(c)
			}
			switch c.Op {
			case "send":
				if bankCommitted {
					t.Fatal("sent twice")
				}
				bankCommitted = true
			case "reconcile":
				if !bankCommitted {
					t.Fatal("unexpected reconcile")
				}
			default:
				t.Fatal(c)
			}
			r.Code = "ok"
		default:
			t.Fatal(service)
		}
		if lose {
			lose = false
			return wire.Result{Code: "lost"}
		}
		return r
	}
	run := func(c wire.Command, want string) {
		t.Helper()
		next, r := merchant(m, c, peer)
		if r.Code != want || r.Rows != nil {
			t.Fatalf("%+v got %+v want %s", c, r, want)
		}
		if want != "ok" && !bytes.Equal(m, next) {
			t.Fatal("rejection committed", c)
		}
		m = next
	}
	check := func(c wire.Command, id, value string) {
		t.Helper()
		next, r := merchant(m, c, nil)
		if r.Code != "ok" || len(r.Rows) != 1 || r.Rows[id] != value || !bytes.Equal(m, next) {
			t.Fatalf("%+v got %+v want %s", c, r, value)
		}
	}
	depot := func(c wire.Command) {
		t.Helper()
		var r wire.Result
		w, r = warehouse(w, c, nil)
		if r.Code != "ok" {
			t.Fatal(c, r)
		}
	}
	depot(wire.Command{Op: "site", ID: "s", Units: 2})
	run(wire.Command{Op: "order", ID: "o", SKU: "k", Units: 3, Amount: 10, Tax: 3}, "ok")
	request := wire.Command{Op: "request", ID: "r", Ref: "o", Actor: "A", Units: 2, Site: "s"}
	run(request, "ok")
	run(wire.Command{Op: "label", ID: "p", Ref: "r", Actor: "B"}, "ok")
	collect := wire.Command{Op: "collect", ID: "r"}
	run(collect, "waiting")
	run(wire.Command{Op: "tender", ID: "p"}, "ok")
	run(wire.Command{Op: "track", ID: "p"}, "ok")
	lose = true
	run(collect, "deferred")
	depot(wire.Command{Op: "restrict", ID: "s", Kind: "frozen"})
	depot(wire.Command{Op: "inspect", ID: "r", Actor: "C", Kind: "scrap"})
	run(collect, "ok")
	run(wire.Command{Op: "confirm", ID: "r", Actor: "C"}, "forbidden")
	run(wire.Command{Op: "confirm", ID: "r", Actor: "D"}, "ok")
	refund := wire.Command{Op: "refund", ID: "t", Ref: "r", Actor: "E"}
	run(refund, "funds")
	run(wire.Command{Op: "fund", ID: "d", Amount: 9}, "ok")
	run(refund, "ok")
	run(wire.Command{Op: "authorize", ID: "t", Actor: "F"}, "ok")
	lose = true
	run(wire.Command{Op: "send", ID: "t"}, "deferred")
	run(wire.Command{Op: "statement", ID: "l", Ref: "t", Amount: 7, Actor: "G"}, "ok")
	run(wire.Command{Op: "reconcile", ID: "t"}, "ok")
	run(wire.Command{Op: "close", Day: 1}, "disputed")
	run(wire.Command{Op: "correct", ID: "l", Actor: "H", Amount: 6}, "ok")
	run(wire.Command{Op: "close", Day: 1}, "ok")
	run(wire.Command{Op: "reverse", ID: "t", Actor: "G"}, "ok")
	run(wire.Command{Op: "amend", ID: "a", Ref: "t", Day: 1, Actor: "G", Amount: -6}, "ok")
	run(wire.Command{Op: "close", Day: 2}, "ok")
	run(request, "ok")
	check(wire.Command{Op: "book", Day: 1, Version: 1}, "1", "6:2:3:0")
	check(wire.Command{Op: "book", Day: 2}, "2", "0:0:9:0:-6")
	check(wire.Command{Op: "line", ID: "l"}, "l", "t:7:corrected:G:H:6:1")
	check(wire.Command{Op: "return", ID: "r"}, "r", "o:s:2:6:2:reversed:scrap:A:C:D")
	check(wire.Command{Op: "payment", ID: "t", Version: 1}, "t", "refund:r:6:2:reversed")
	check(wire.Command{Op: "entitlement", ID: "o"}, "o", "k:3:1:10:3")
}
