package main

import (
	"bytes"
	"network/wire"
	"reflect"
	"testing"
)

type hireCmd = wire.Command

type rentalHistory struct {
	t                 *testing.T
	data, stock, cash []byte
	credit            string
	lose              bool
	calls             int
}

func (h *rentalHistory) peer(service string, c hireCmd) wire.Result {
	h.t.Helper()
	h.calls++
	var r wire.Result
	switch service {
	case "warehouse":
		if c.ID != "L~A" && c.ID != "L~P~A" {
			h.t.Fatal(c)
		}
		h.stock, r = warehouse(h.stock, c, nil)
	case "merchant":
		if c != (hireCmd{Op: "fund", ID: "L~B", Amount: 146}) {
			h.t.Fatal(c)
		}
		h.cash, r = merchant(h.cash, c, nil)
	case "sales":
		if c != (hireCmd{Op: "account", ID: "Y"}) {
			h.t.Fatal(c)
		}
		r = row("Y", "USD:1000:1:active:50:%s:0", h.credit)
	default:
		h.t.Fatal(service)
	}
	if h.lose {
		if r.Code != "ok" {
			h.t.Fatal(c, r)
		}
		return wire.Result{Code: "lost"}
	}
	return r
}

func (h *rentalHistory) check(c hireCmd, code string, rows map[string]string) {
	h.t.Helper()
	calls := h.calls
	next, r := rental(h.data, c, h.peer)
	if r.Code != code || !reflect.DeepEqual(r.Rows, rows) || h.calls > calls+1 || (code != "ok" || rows != nil) && !bytes.Equal(h.data, next) {
		h.t.Fatalf("%+v got %+v want %s %v", c, r, code, rows)
	}
	h.data = next
}
func (h *rentalHistory) ok(c hireCmd) { h.t.Helper(); h.check(c, "ok", nil) }
func (h *rentalHistory) retry(c hireCmd) {
	h.t.Helper()
	calls := h.calls
	h.lose = true
	h.check(c, "deferred", nil)
	h.lose = false
	h.ok(c)
	h.ok(c)
	if h.calls != calls+2 {
		h.t.Fatalf("unexpected peer calls on %+v", c)
	}
}
func newRentalHistory(t *testing.T) *rentalHistory {
	t.Helper()
	h := &rentalHistory{t: t, credit: "0"}
	for _, c := range []hireCmd{{Op: "site", ID: "S", Units: 3}, {Op: "receive", ID: "I", Site: "S", SKU: "X", Units: 1}, {Op: "receive", ID: "P", Site: "S", SKU: "Y", Units: 2}} {
		var r wire.Result
		h.stock, r = warehouse(h.stock, c, nil)
		if r.Code != "ok" {
			t.Fatal(c, r)
		}
	}
	h.ok(hireCmd{Op: "class", ID: "C", SKU: "X", Amount: 101, Tax: 10, Day: 20, Units: 10})
	h.ok(hireCmd{Op: "acquire", ID: "A", Ref: "C", Site: "S", Actor: "K"})
	h.retry(hireCmd{Op: "reserve", ID: "A"})
	h.ok(hireCmd{Op: "advance", Day: 2})
	h.retry(hireCmd{Op: "commission", ID: "A"})
	return h
}

func TestRentalMaintenanceAndDepreciation(t *testing.T) {
	h := newRentalHistory(t)
	h.ok(hireCmd{Op: "inspect", ID: "A", Actor: "Z", Kind: "fail"})
	h.ok(hireCmd{Op: "work", ID: "A", Ref: "A", SKU: "Y", Units: 2, Amount: 7, Actor: "T"})
	h.retry(hireCmd{Op: "secure", ID: "A"})
	h.retry(hireCmd{Op: "install", ID: "A", Actor: "T"})
	h.ok(hireCmd{Op: "advance", Day: 5})
	h.ok(hireCmd{Op: "snapshot", ID: "H", Site: "S"})
	h.check(hireCmd{Op: "certify", ID: "A", Actor: "T", Kind: "pass"}, "forbidden", nil)
	h.ok(hireCmd{Op: "certify", ID: "A", Actor: "Z", Kind: "fail"})
	h.ok(hireCmd{Op: "retire", ID: "A", Actor: "Z", Amount: 70})
	h.ok(hireCmd{Op: "advance", Day: 30})
	h.check(hireCmd{Op: "value", ID: "A", Day: 4}, "ok", map[string]string{"A": "101:18:83:0:0"})
	h.check(hireCmd{Op: "value", ID: "A", Day: 30}, "ok", map[string]string{"A": "101:27:74:70:-4"})
	h.check(hireCmd{Op: "performance", ID: "A"}, "ok", map[string]string{"A": "0:0:0:7:27:-34"})
	h.check(hireCmd{Op: "capital", ID: "H"}, "ok", map[string]string{"H": "S:5:1:101:27:74:0"})
	h.ok(hireCmd{Op: "snapshot", ID: "J", Site: "S"})
	h.check(hireCmd{Op: "capital", ID: "J"}, "ok", map[string]string{"J": "S:30:0:0:0:0:-4"})
}

func TestRentalLateReturnAndBilling(t *testing.T) {
	h := newRentalHistory(t)
	h.ok(hireCmd{Op: "rate", ID: "D", Ref: "C", Amount: 20, Units: 2, Tax: 3})
	h.ok(hireCmd{Op: "renter", ID: "R", Ref: "Y", Amount: 1000, Day: 20})
	h.ok(hireCmd{Op: "deposit", ID: "M", Ref: "R", Amount: 100})
	h.check(hireCmd{Op: "find", Ref: "D", Site: "S", Day: 2, Units: 2}, "ok", map[string]string{"D": "A:0:3:40"})
	h.ok(hireCmd{Op: "book", ID: "B", Ref: "A", Key: "D", Actor: "R", Day: 2, Units: 1})
	h.ok(hireCmd{Op: "book", ID: "F", Ref: "A", Key: "D", Actor: "R", Day: 4, Units: 1})
	h.check(hireCmd{Op: "extend", ID: "B", Units: 2}, "busy", nil)
	h.ok(hireCmd{Op: "extend", ID: "B", Units: 1})
	pickup := hireCmd{Op: "pickup", ID: "B", Actor: "R"}
	h.credit = "1"
	h.check(pickup, "credit", nil)
	h.credit = "0"
	h.ok(pickup)
	h.ok(hireCmd{Op: "advance", Day: 4})
	h.check(hireCmd{Op: "extend", ID: "B", Units: 0}, "late", nil)
	h.check(hireCmd{Op: "pickup", ID: "F", Actor: "R"}, "busy", nil)
	h.ok(hireCmd{Op: "advance", Day: 5})
	h.ok(hireCmd{Op: "return", ID: "B", Actor: "K", Units: 6})
	h.check(hireCmd{Op: "wallet", ID: "R"}, "ok", map[string]string{"R": "Y:20:1000:100:60:40:0"})
	h.ok(hireCmd{Op: "advance", Day: 6})
	h.ok(hireCmd{Op: "assess", ID: "B", Actor: "Z", Kind: "damage", Amount: 20})
	h.check(hireCmd{Op: "invoice", ID: "B", Version: 1}, "ok", map[string]string{"B": "40:80:6:20:146:40"})
	h.check(hireCmd{Op: "retire", ID: "A", Actor: "Z"}, "busy", nil)
	h.ok(hireCmd{Op: "cancel", ID: "F", Actor: "R"})
	h.ok(hireCmd{Op: "retire", ID: "A", Actor: "Z"})
	h.check(hireCmd{Op: "lien", ID: "R"}, "ok", map[string]string{"B": "106:1"})
	h.check(hireCmd{Op: "settle", ID: "B"}, "balance", nil)
	h.ok(hireCmd{Op: "pay", ID: "P", Ref: "B", Actor: "R", Amount: 106})
	h.retry(hireCmd{Op: "settle", ID: "B"})
	h.check(hireCmd{Op: "invoice", ID: "B"}, "ok", map[string]string{"B": "40:80:6:20:146:40:106:0"})
	h.check(hireCmd{Op: "performance", ID: "A"}, "ok", map[string]string{"A": "146:146:146:0:36:110"})
	h.check(hireCmd{Op: "lien", ID: "R"}, "ok", map[string]string{})
}
