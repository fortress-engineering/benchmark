package main

import (
	"testing"

	"network/wire"
)

func biddingHistory(t *testing.T) *history {
	t.Helper()
	h := &history{t: t, run: supply}
	h.step(wire.Command{Op: "supplier", ID: "V", Amount: 5, Day: 1, Kind: "import"}, "ok")
	h.step(wire.Command{Op: "terms", ID: "A", Ref: "V", SKU: "X", Amount: 1, Units: 1, Tax: 5000, Day: 8}, "ok")
	h.step(wire.Command{Op: "plan", ID: "F", Site: "S", SKU: "X", Units: 1, Amount: 9}, "ok")
	h.peer = func(service string, c wire.Command) wire.Result {
		if service != "warehouse" || c != (wire.Command{Op: "stock", Site: "S", SKU: "X"}) {
			t.Fatalf("survey called %s %+v", service, c)
		}
		return row("X", 3, 2, 0, 0, 6, "open")
	}
	h.step(wire.Command{Op: "survey", ID: "F"}, "ok")
	h.peer = nil
	h.check(wire.Command{Op: "forecast", ID: "F"}, "F", "S:X:1:9:1:6:1")
	for _, id := range []string{"T", "U"} {
		h.step(wire.Command{Op: "solicit", ID: id, Ref: "F", Units: 3, Day: 2, Actor: "a"}, "ok")
		h.step(wire.Command{Op: "bid", ID: id, Ref: id, Key: "A", Amount: 1, Day: 3}, "ok")
	}
	h.check(wire.Command{Op: "forecast", ID: "F"}, "F", "S:X:1:9:1:0:1")
	return h
}

func TestEligibilityOnAwardDay(t *testing.T) {
	h := biddingHistory(t)
	rank := wire.Command{Op: "rank", ID: "T"}
	h.step(wire.Command{Op: "advance", Day: 3}, "ok")
	h.check(rank, "T", "T:V:5:2:3")
	h.step(wire.Command{Op: "award", ID: "P", Ref: "U", Actor: "b"}, "ok")
	h.step(rank, "empty")
	h.step(wire.Command{Op: "revise", ID: "V", Amount: 4, Day: 2}, "exposure")
	h.step(wire.Command{Op: "terminate", ID: "P", Actor: "b"}, "ok")
	h.step(wire.Command{Op: "advance", Day: 8}, "ok")
	h.check(rank, "T", "T:V:5:2:3")
	h.step(wire.Command{Op: "advance", Day: 9}, "ok")
	h.step(rank, "empty")
	h.step(wire.Command{Op: "award", ID: "Q", Ref: "T", Actor: "b"}, "empty")
	h.check(wire.Command{Op: "agreement", ID: "A"}, "A", "V:X:1:1:5000:8:active")
}

func TestSplitAwardSettlement(t *testing.T) {
	h := biddingHistory(t)
	h.step(wire.Command{Op: "advance", Day: 4}, "ok")
	h.step(wire.Command{Op: "award", ID: "P", Ref: "T", Actor: "b"}, "ok")
	h.step(wire.Command{Op: "revise", ID: "V", Amount: 10, Day: 30}, "ok")
	h.step(wire.Command{Op: "slot", ID: "W", Site: "S", Units: 3, Day: 4}, "ok")
	h.step(wire.Command{Op: "book", ID: "D", Ref: "P", Key: "W", Units: 1}, "ok")
	h.step(wire.Command{Op: "book", ID: "E", Ref: "P", Key: "W", Units: 2}, "ok")
	h.check(wire.Command{Op: "inbound", ID: "D"}, "D", "P:W:1:1:0:scheduled:0:0:-:-")
	h.check(wire.Command{Op: "inbound", ID: "E"}, "E", "P:W:2:4:2:scheduled:0:0:-:-")
	w := &history{t: t, run: warehouse}
	w.step(wire.Command{Op: "site", ID: "S", Units: 3}, "ok")
	m := &history{t: t, run: merchant}
	m.step(wire.Command{Op: "fund", ID: "F", Amount: 5}, "ok")
	m.peer = func(service string, c wire.Command) wire.Result {
		if service != "bank" || c.Op != "send" {
			t.Fatalf("unexpected bank request %s %+v", service, c)
		}
		return result("ok")
	}
	// Lose acknowledgements after real peer commits and recover by ID.
	h.peer = func(service string, c wire.Command) wire.Result {
		var r wire.Result
		switch service {
		case "warehouse":
			w.state, r = warehouse(w.state, c, nil)
		case "merchant":
			m.state, r = merchant(m.state, c, nil)
		default:
			t.Fatalf("unexpected peer %s", service)
		}
		if c.Op != "payment" && r.Code == "ok" {
			return result("lost")
		}
		return r
	}
	for _, id := range []string{"E", "D"} {
		h.step(wire.Command{Op: "arrive", ID: id, Actor: "c"}, "ok")
		h.step(wire.Command{Op: "accept", ID: id, Actor: "d"}, "ok")
		h.step(wire.Command{Op: "putaway", ID: id}, "deferred")
		h.step(wire.Command{Op: "putaway", ID: id}, "ok")
		h.step(wire.Command{Op: "invoice", ID: id, Ref: id, Amount: 1, Actor: "e"}, "ok")
	}
	w.check(wire.Command{Op: "stock", Site: "S", SKU: "X"}, "X", "3:0:0:0:0:open")
	h.check(wire.Command{Op: "quality", ID: "V"}, "V", "3:3:3:0")
	h.step(wire.Command{Op: "advance", Day: 6}, "ok")
	h.check(wire.Command{Op: "aging", ID: "V"}, "V", "0:5:0:0:4")
	h.step(wire.Command{Op: "rank", ID: "U"}, "empty")
	h.step(wire.Command{Op: "resolve", ID: "E", Actor: "f", Amount: 4, Tax: 2}, "ok")
	h.step(wire.Command{Op: "approve", ID: "E", Actor: "f"}, "forbidden")
	for _, id := range []string{"E", "D"} {
		h.step(wire.Command{Op: "approve", ID: id, Actor: "g"}, "ok")
		h.step(wire.Command{Op: "remit", ID: id}, "deferred")
		h.step(wire.Command{Op: "remit", ID: id}, "ok")
		h.step(wire.Command{Op: "clear", ID: id}, "waiting")
		m.step(wire.Command{Op: "authorize", ID: "P:" + id, Actor: "h"}, "ok")
		m.step(wire.Command{Op: "send", ID: "P:" + id}, "ok")
		h.step(wire.Command{Op: "clear", ID: id}, "ok")
		if id == "E" {
			h.check(wire.Command{Op: "partner", ID: "V"}, "V", "import:active:10:30:5:1")
			h.check(wire.Command{Op: "bill", ID: id}, id, "E:1:0:5:paid:e:f:g:6")
		}
	}
	h.peer = nil
	h.step(wire.Command{Op: "clear", ID: "D"}, "ok")
	h.step(wire.Command{Op: "remit", ID: "E"}, "ok")
	h.check(wire.Command{Op: "partner", ID: "V"}, "V", "import:active:10:30:0:0")
	h.check(wire.Command{Op: "purchase", ID: "P"}, "P", "V:T:3:5:2:3:complete:3:3:3:3")
	h.check(wire.Command{Op: "rank", ID: "U"}, "U", "U:V:5:2:3")
	m.check(wire.Command{Op: "balance"}, "cash", "0:0:0:5:0:1")
}
