package main

import (
	"orders/internal/trade"
	"testing"
)

func TestCollection(t *testing.T) {
	call := shippedRetail(t)
	for _, c := range []Command{
		{Op: "terms", Work: trade.Input{Customer: "A", Currency: "EUR", Day: 5, Limit: 1000, Rate: 2000}},
		{Op: "rate", Work: trade.Input{Currency: "EUR", Rate: 110}},
		{Op: "offer", Work: trade.Input{Key: "quote", Customer: "A", ID: "one", Amount: 100}},
		{Op: "bill", Work: trade.Input{Key: "quote"}},
		{Op: "rate", Work: trade.Input{Currency: "EUR", Rate: 125}},
		{Op: "deposit", Work: trade.Input{Key: "cash", Customer: "A", Amount: 120}},
		{Op: "match", Work: trade.Input{Key: "m", Ref: "quote", From: "cash", Amount: 120}},
	} {
		if code, _ := call(c); code != "ok" {
			t.Fatal(c, code)
		}
	}
	_, v := call(Command{Op: "report"})
	if v.Invoices["quote"].Open != 0 || v.Journal[2].FX != -18 {
		t.Fatal(v.Journal)
	}
	code, v := call(Command{Op: "unmatch", Work: trade.Input{Key: "m"}})
	if code != "ok" || v.Receipts["cash"].Free != 120 || v.Invoices["quote"].Open != 120 {
		t.Fatal(code, v)
	}
}
