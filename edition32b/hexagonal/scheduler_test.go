package main

import (
	"bytes"
	"network/wire"
	"testing"
)

func TestFencedWorkerDelivery(t *testing.T) {
	var state []byte
	calls := 0
	peer := func(service string, c wire.Command) wire.Result {
		calls++
		if service != "merchant" || c != (wire.Command{Op: "send", ID: "P:bill"}) {
			t.Fatal(service, c)
		}
		if calls == 1 {
			return wire.Result{Code: "lost"}
		}
		return wire.Result{Code: "ok"}
	}
	step := func(c wire.Command, code string, expected ...string) {
		t.Helper()
		next, r := runScheduler(state, c, peer)
		if r.Code != code || (code != "ok" && !bytes.Equal(next, state)) ||
			(len(expected) > 0 && r.Rows[c.ID] != expected[0]) {
			t.Fatalf("%+v: %+v, want %s %v", c, r, code, expected)
		}
		state = next
	}
	step(wire.Command{Op: "lane", ID: "L", Units: 1, Day: 2, Amount: 2, Tax: 3}, "ok")
	step(wire.Command{Op: "register", ID: "w", Ref: "L", Kind: "payment", Day: 12}, "ok")
	step(wire.Command{Op: "register", ID: "v", Ref: "L", Kind: "all", Day: 12}, "ok")
	step(wire.Command{Op: "run", ID: "r", Ref: "L", Actor: "a"}, "ok")
	step(wire.Command{Op: "task", ID: "B", Ref: "r", Kind: "payment", Key: "K", Amount: 1, Day: 1}, "ok")
	step(wire.Command{Op: "task", ID: "A", Ref: "r", Kind: "payment", Key: "P:bill", Amount: 1, Day: 1}, "ok")
	step(wire.Command{Op: "task", ID: "0", Ref: "r", Kind: "payment", Key: "Q~grant", Amount: 2, Day: 4}, "ok")
	step(wire.Command{Op: "publish", ID: "r", Actor: "a"}, "ok")
	step(wire.Command{Op: "advance", Day: 4}, "ok")
	step(wire.Command{Op: "next", ID: "w"}, "ok", "A:2:1")
	step(wire.Command{Op: "claim", ID: "l", Ref: "B", Actor: "w"}, "priority")
	step(wire.Command{Op: "claim", ID: "l", Ref: "A", Actor: "w"}, "ok")
	step(wire.Command{Op: "pause", ID: "L"}, "ok")
	step(wire.Command{Op: "renew", ID: "l", Actor: "w"}, "ok")
	step(wire.Command{Op: "resume", ID: "L"}, "ok")
	step(wire.Command{Op: "advance", Day: 7}, "ok")
	step(wire.Command{Op: "reap", ID: "l"}, "early")
	step(wire.Command{Op: "advance", Day: 8}, "ok")
	step(wire.Command{Op: "deliver", ID: "l", Actor: "w"}, "expired")
	step(wire.Command{Op: "next", ID: "w"}, "busy")
	step(wire.Command{Op: "next", ID: "v"}, "capacity")
	step(wire.Command{Op: "reap", ID: "l"}, "ok")
	step(wire.Command{Op: "job", ID: "A"}, "ok", "r:payment:P~bill:waiting:9:1:0:-")
	step(wire.Command{Op: "snapshot", ID: "s", Ref: "L"}, "ok")
	step(wire.Command{Op: "advance", Day: 9}, "ok")
	for _, id := range []string{"B", "0"} {
		step(wire.Command{Op: "claim", ID: id, Ref: id, Actor: "v"}, "ok")
		step(wire.Command{Op: "fail", ID: id, Kind: "permanent", Actor: "v"}, "ok")
	}
	step(wire.Command{Op: "claim", ID: "new", Ref: "A", Actor: "w"}, "ok")
	step(wire.Command{Op: "deliver", ID: "l", Actor: "w"}, "conflict")
	delivery := wire.Command{Op: "deliver", ID: "new", Actor: "w"}
	step(delivery, "deferred")
	step(delivery, "ok")
	step(wire.Command{Op: "suspend", ID: "w"}, "ok")
	step(delivery, "ok")
	step(wire.Command{Op: "history", ID: "s"}, "ok", "L:8:1:0:1:0:0:5:0")
	if calls != 2 {
		t.Fatal(calls)
	}
}
