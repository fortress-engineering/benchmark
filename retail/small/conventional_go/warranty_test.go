package main

import (
	"orders/internal/trade"
	"testing"
)

func shippedRetail(t *testing.T) func(Command) (string, State) {
	t.Helper()
	call := reserve(t)
	for _, op := range []string{"pay", "ship"} {
		if code, _ := call(Command{Op: op, ID: "one"}); code != "ok" {
			t.Fatal(op, code)
		}
	}
	return call
}
func TestEntitlement(t *testing.T) {
	call := shippedRetail(t)
	w := trade.Input{Key: "w", Actor: "Clerk", Units: 11, ID: "one", Day: 1}
	if code, _ := call(Command{Op: "warrant", Work: w}); code != "ok" {
		t.Fatal(code)
	}
	w.Key = "b"
	if code, _ := call(Command{Op: "warrant", Work: w}); code != "capacity" {
		t.Fatal(code)
	}
	w.Key = "w"
	if code, _ := call(Command{Op: "validate", Work: w}); code != "forbidden" {
		t.Fatal(code)
	}
	w.Actor = "Agent"
	call(Command{Op: "advance", Day: 1})
	if code, _ := call(Command{Op: "validate", Work: w}); code != "ok" {
		t.Fatal(code)
	}
	call(Command{Op: "advance", Day: 2})
	code, state := call(Command{Op: "replace", Work: w})
	if code != "ok" || state.Warranties["w"].Status != "replaced" || state.Revenue != 1040 {
		t.Fatal(code, state)
	}
}
