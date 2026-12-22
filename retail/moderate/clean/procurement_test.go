package main

import "testing"

func TestPurchaseMatching(t *testing.T) {
	run := session()
	run(Command{Op: "list", SKU: "G", Price: 30})
	for _, c := range []Command{
		{Op: "purchase", PO: "p", SKU: "G", Supplier: "s", Actor: "b", Role: "buyer", Units: 5, Price: 20},
		{Op: "authorize", PO: "p", Actor: "m", Role: "manager"},
		{Op: "receive", PO: "p", Actor: "r", Role: "receiving", Units: 5, Lot: "l"},
		{Op: "grade", PO: "p", Actor: "q", Role: "quality", Units: 4, Lot: "l"},
	} {
		if code, _ := run(c); code != "ok" {
			t.Fatal(c, code)
		}
	}
	invoice := Command{Op: "invoice", PO: "p", Bill: "i", Actor: "a", Role: "payables", Amount: 100}
	if code, _ := run(invoice); code != "mismatch" {
		t.Fatal(code)
	}
	invoice.Amount = 80
	if code, _ := run(invoice); code != "ok" {
		t.Fatal(code)
	}
	code, s := run(Command{Op: "settle", PO: "p", Actor: "t", Role: "treasury"})
	if code != "ok" || s.Products["G"].Stock != 4 || s.Purchases["p"].Invoiced != 80 || s.Revenue != 0 {
		t.Fatal(code, s)
	}
}
