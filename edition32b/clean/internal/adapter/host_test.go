package adapter

import (
	"bytes"
	"testing"

	"network/wire"
)

func TestRecoveryAndClose(t *testing.T) {
	var merchant, warehouse []byte
	depot := func(c wire.Command) wire.Result {
		t.Helper()
		var reply wire.Result
		warehouse, reply = Warehouse(warehouse, c, nil)
		if reply.Code != "ok" {
			t.Fatalf("warehouse %v: %v", c, reply)
		}
		return reply
	}
	dockCalls, bankCalls := 0, 0
	provider := func(service string, c wire.Command) wire.Result {
		t.Helper()
		switch service {
		case "warehouse":
			reply := depot(c)
			if c.Op == "dock" {
				dockCalls++
				if dockCalls == 1 {
					return wire.Result{Code: "lost"}
				}
			}
			return reply
		case "bank":
			bankCalls++
			want := wire.Command{Op: "send", ID: "p", Amount: 50, Kind: "refund"}
			if bankCalls == 2 {
				want.Op = "reconcile"
			}
			if c != want || bankCalls > 2 {
				t.Fatalf("unexpected bank command %v", c)
			}
			if bankCalls == 1 {
				return wire.Result{Code: "lost"}
			}
			return wire.Result{Code: "ok"}
		}
		t.Fatalf("unexpected service %s", service)
		return wire.Result{}
	}
	check := func(c wire.Command, want string) {
		t.Helper()
		next, reply := Merchant(merchant, c, provider)
		if reply.Code != want || reply.Rows != nil {
			t.Fatalf("%v: %v, want %s", c, reply, want)
		}
		if want != "ok" && !bytes.Equal(next, merchant) {
			t.Fatalf("state changed after %v", c)
		}
		merchant = next
	}
	view := func(c wire.Command, key, want string) {
		t.Helper()
		next, reply := Merchant(merchant, c, nil)
		if !bytes.Equal(next, merchant) || reply.Code != "ok" || len(reply.Rows) != 1 || reply.Rows[key] != want {
			t.Fatalf("%v: %v, want %s", c, reply, want)
		}
	}
	depot(wire.Command{Op: "site", ID: "s", Units: 1})
	check(wire.Command{Op: "order", ID: "o", SKU: "k", Units: 2, Amount: 101, Tax: 11}, "ok")
	request := wire.Command{Op: "request", ID: "r", Ref: "o", Units: 1, Actor: "a", Site: "s"}
	check(request, "ok")
	check(wire.Command{Op: "collect", ID: "r"}, "deferred")
	depot(wire.Command{Op: "restrict", ID: "s", Kind: "frozen"})
	depot(wire.Command{Op: "inspect", ID: "r", Kind: "scrap", Actor: "b"})
	check(wire.Command{Op: "collect", ID: "r"}, "ok")
	check(wire.Command{Op: "confirm", ID: "r", Actor: "b"}, "forbidden")
	check(wire.Command{Op: "confirm", ID: "r", Actor: "c"}, "ok")
	check(wire.Command{Op: "fund", ID: "f", Amount: 80}, "ok")
	check(wire.Command{Op: "refund", ID: "p", Ref: "r", Actor: "d"}, "ok")
	check(wire.Command{Op: "authorize", ID: "p", Actor: "e"}, "ok")
	check(wire.Command{Op: "send", ID: "p"}, "deferred")
	view(wire.Command{Op: "balance"}, "cash", "80:50:30:0:0:1")
	check(wire.Command{Op: "statement", ID: "l", Ref: "p", Actor: "f", Amount: 56}, "ok")
	check(wire.Command{Op: "reconcile", ID: "p"}, "ok")
	check(wire.Command{Op: "close", Day: 1}, "disputed")
	check(wire.Command{Op: "correct", ID: "l", Actor: "g", Amount: 50}, "ok")
	check(wire.Command{Op: "close", Day: 1}, "ok")
	check(wire.Command{Op: "amend", ID: "a", Ref: "p", Day: 1, Actor: "h", Amount: -50}, "ok")
	check(wire.Command{Op: "reverse", ID: "p", Actor: "h"}, "ok")
	check(wire.Command{Op: "send", ID: "p"}, "ok")
	check(request, "ok")
	check(wire.Command{Op: "close", Day: 2}, "ok")
	view(wire.Command{Op: "book", Day: 1}, "1", "50:5:30:0:0")
	view(wire.Command{Op: "book", Day: 2}, "2", "0:0:80:0:-50")
	view(wire.Command{Op: "book", Day: 2, Version: 1}, "2", "0:0:80:0")
	view(wire.Command{Op: "return", ID: "r"}, "r", "o:s:1:50:5:reversed:scrap:a:b:c")
	view(wire.Command{Op: "payment", ID: "p", Version: 1}, "p", "refund:r:50:5:reversed")
	if bankCalls != 2 || dockCalls != 2 {
		t.Fatalf("bank calls %d, dock calls %d", bankCalls, dockCalls)
	}
}
