package main

import (
	"orders/internal/trade"
	"testing"
)

func TestRevokeParent(t *testing.T) {
	call := session()
	for _, c := range []Command{
		{Op: "depot", Work: trade.Input{Key: "A", Limit: 10}},
		{Op: "grant", Work: trade.Input{Key: "root", From: "A", To: "C", Ref: "cashier", Actor: "a", Role: "admin", Day: 3}},
		{Op: "delegate", Work: trade.Input{Key: "leaf", Actor: "C", To: "D", Ref: "root", Day: 2}},
		{Op: "batch", Work: trade.Input{Key: "1", From: "A", Actor: "D"}},
		{Op: "rescind", Work: trade.Input{Key: "root", Actor: "a", Role: "admin"}},
	} {
		if code, _ := call(c); code != "ok" {
			t.Fatal(c, code)
		}
	}
	code, v := call(Command{Op: "batch", Work: trade.Input{Key: "2", From: "A", Actor: "D"}})
	if code != "forbidden" || len(v.Batches) != 1 {
		t.Fatal(code, v)
	}
}
