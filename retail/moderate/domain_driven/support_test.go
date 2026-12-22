package main

import "testing"

func delivered(t *testing.T) func(Command) (string, State) {
	apply := routed(t)
	apply(Command{Op: "pack", ID: "one", Parcel: "all", Units: 11})
	if code, _ := apply(Command{Op: "ship", ID: "one"}); code != "ok" {
		t.Fatal(code)
	}
	return apply
}
func request(key string, points int) Command {
	return Command{Op: "claim", ID: "one", Actor: "caller", Case: key, Locale: "en", Currency: "USD", Points: points}
}
func TestClaimRelease(t *testing.T) {
	apply := delivered(t)
	for _, step := range []struct {
		c    Command
		code string
	}{
		{request("x", 1040), "ok"}, {request("y", 1), "capacity"},
		{Command{Op: "advance", Day: 8}, "ok"},
		{Command{Op: "deny", Case: "x", Role: "service", Actor: "agent"}, "forbidden"},
		{Command{Op: "deny", Case: "x", Role: "supervisor", Actor: "agent"}, "ok"},
		{request("y", 1040), "ok"}, {Command{Op: "return", ID: "one"}, "ok"},
		{Command{Op: "approve", Case: "y", Role: "service", Actor: "agent"}, "ok"},
		{Command{Op: "redeem", Case: "y", Actor: "caller"}, "ok"},
		{Command{Op: "redeem", Case: "y", Actor: "caller"}, "conflict"},
	} {
		if code, _ := apply(step.c); code != step.code {
			t.Fatal(step, code)
		}
	}
}
