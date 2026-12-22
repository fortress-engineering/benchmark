package main

import (
	"orders/internal/trade"
	"testing"
)

func TestShortPick(t *testing.T) {
	call := shippedRetail(t)
	for _, c := range []Command{
		{Op: "depot", Work: trade.Input{Key: "A", Limit: 10}},
		{Op: "inbound", Work: trade.Input{Key: "b", To: "A", SKU: "X", Ref: "L", Units: 10, Day: 20, Amount: 1}},
		{Op: "warrant", Work: trade.Input{Key: "w", ID: "one", Units: 11, Actor: "A", Day: 3}},
		{Op: "validate", Work: trade.Input{Key: "w", Actor: "B"}},
	} {
		if code, _ := call(c); code != "ok" {
			t.Fatal(c, code)
		}
	}
	code, v := call(Command{Op: "pick", Work: trade.Input{Key: "p", Ref: "w", From: "A"}})
	if code != "capacity" || v.Bins["b"].Held != 0 || len(v.Picks) != 0 {
		t.Fatal(code, v)
	}
}
