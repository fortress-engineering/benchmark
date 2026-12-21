package main

import (
	"orders/internal/commerce"
	"testing"
)

type Command = commerce.Command
type State = commerce.State

func session() func(Command) (string, State) {
	d := commerce.Open()
	return func(c Command) (string, State) { result := d.Receive(c); return result.Code, result.State }
}

func reserve(t *testing.T) func(Command) (string, State) {
	t.Helper()
	apply := session()
	for _, c := range []Command{
		{Op: "account", Customer: "A", Active: true},
		{Op: "list", SKU: "X", Price: 105},
		{Op: "restock", SKU: "X", Units: 20},
		{Op: "place", ID: "one", SKU: "X", Customer: "A", Units: 11},
	} {
		if code, _ := apply(c); code != "ok" {
			t.Fatalf("%s: %s", c.Op, code)
		}
	}
	return apply
}

func TestRefundOnce(t *testing.T) {
	apply := reserve(t)
	for _, step := range []struct {
		op, code    string
		cash, units int
	}{
		{"pay", "ok", 1040, 9}, {"pay", "conflict", 1040, 9},
		{"ship", "ok", 1040, 9}, {"cancel", "conflict", 1040, 9},
		{"return", "ok", 0, 20}, {"return", "conflict", 0, 20},
	} {
		code, s := apply(Command{Op: step.op, ID: "one"})
		if code != step.code || s.Revenue != step.cash || s.Products["X"].Stock != step.units {
			t.Fatalf("%s: %s %+v", step.op, code, s)
		}
	}
}

func TestDeadlineAndReprice(t *testing.T) {
	apply := reserve(t)
	apply(Command{Op: "schedule", ID: "one", Day: 2})
	apply(Command{Op: "list", SKU: "X", Price: 99})
	code, s := apply(Command{Op: "amend", ID: "one", Units: 9})
	if code != "ok" || s.Orders["one"].Total != 891 || s.Products["X"].Stock != 11 {
		t.Fatal(s)
	}
	code, s = apply(Command{Op: "amend", ID: "one", Units: 21})
	if code != "shortage" || s.Orders["one"].Units != 9 {
		t.Fatal(s)
	}
	apply(Command{Op: "advance", Day: 1})
	code, s = apply(Command{Op: "advance", Day: 2})
	if code != "ok" || s.Orders["one"].Status != "cancelled" || s.Products["X"].Stock != 20 || len(s.Deadlines) != 0 {
		t.Fatal(s)
	}
	if len(s.History) != 3 || s.History[2].Action != "expire" {
		t.Fatal(s.History)
	}
}

func TestHoldAndDelivery(t *testing.T) {
	apply := reserve(t)
	apply(Command{Op: "subscribe", Customer: "A", Active: true})
	apply(Command{Op: "pay", ID: "one"})
	apply(Command{Op: "hold", ID: "one"})
	if code, s := apply(Command{Op: "ship", ID: "one"}); code != "held" || len(s.Notices) != 0 {
		t.Fatal(s)
	}
	apply(Command{Op: "release", ID: "one"})
	apply(Command{Op: "ship", ID: "one"})
	for i := 1; i <= 3; i++ {
		code, s := apply(Command{Op: "deliver", ID: "one", Failed: true})
		if code != "ok" || s.Notices["one"].Attempts != i {
			t.Fatal(s)
		}
	}
	if code, _ := apply(Command{Op: "deliver", ID: "one"}); code != "conflict" {
		t.Fatal(code)
	}
	apply(Command{Op: "retry", ID: "one"})
	code, s := apply(Command{Op: "deliver", ID: "one"})
	if code != "ok" || s.Notices["one"].Attempts != 1 || s.Notices["one"].Status != "delivered" {
		t.Fatal(s)
	}
}

func TestOrderIsolation(t *testing.T) {
	apply := reserve(t)
	apply(Command{Op: "place", ID: "two", Customer: "A", SKU: "X", Units: 9})
	apply(Command{Op: "pay", ID: "two"})
	apply(Command{Op: "schedule", ID: "one", Day: 3})
	code, s := apply(Command{Op: "advance", Day: 4})
	if code != "ok" || s.Orders["two"].Status != "paid" || s.Revenue != 945 || s.Products["X"].Stock != 11 {
		t.Fatal(s)
	}
}
