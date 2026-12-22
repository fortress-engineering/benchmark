package main

import "testing"

func TestIndependentApproval(t *testing.T) {
	apply := delivered(t)
	for _, step := range []struct {
		c    Command
		code string
	}{
		{Command{Op: "budget", Country: "US", Actor: "desk", Role: "treasury", Points: 70}, "ok"},
		{request("a", 71), "budget"}, {request("a", 70), "ok"},
		{Command{Op: "interpret", Case: "a", Actor: "caller", Locale: "en", Language: "fr"}, "ok"},
		{Command{Op: "approve", Case: "a", Actor: "agent", Role: "service"}, "ok"},
		{Command{Op: "redeem", Case: "a", Actor: "caller"}, "conflict"},
		{Command{Op: "countersign", Case: "a", Actor: "agent", Role: "payments"}, "forbidden"},
		{Command{Op: "countersign", Case: "a", Actor: "other", Role: "payments"}, "ok"},
		{Command{Op: "redeem", Case: "a", Actor: "caller"}, "ok"}, {request("b", 1), "budget"},
	} {
		if code, _ := apply(step.c); code != step.code {
			t.Fatal(step, code)
		}
	}
}
func TestRecoveryOnce(t *testing.T) {
	apply := delivered(t)
	apply(Command{Op: "return", ID: "one"})
	apply(Command{Op: "inspect", ID: "one", Actor: "inspector", Role: "quality", Units: 3})
	for _, n := range []int{2, 1, 1} {
		code, s := apply(Command{Op: "recover", ID: "one", Actor: "desk", Role: "supplier", Units: n})
		if code == "capacity" && s.Inspections["one"].Recovered == 3 && s.Products["X"].Stock == 20 {
			return
		}
		if code != "ok" {
			t.Fatal(code)
		}
	}
	t.Fatal("over-recovered")
}
