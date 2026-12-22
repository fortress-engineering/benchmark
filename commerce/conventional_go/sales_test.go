package main

import (
	"testing"

	"network/wire"
)

func salesHistory(t *testing.T, price, rate int) *history {
	t.Helper()
	h := &history{t: t, run: sales}
	h.step(wire.Command{Op: "customer", ID: "B", Amount: 1_000_000_000_000, Kind: "EUR", Day: 1}, "ok")
	h.step(wire.Command{Op: "rate", ID: "R", Kind: "EUR", Amount: rate}, "ok")
	h.step(wire.Command{Op: "tariff", ID: "T", SKU: "X", Kind: "EUR", Amount: price, Units: 1, Day: 90}, "ok")
	return h
}

func TestSalesCommitmentAndRecall(t *testing.T) {
	h := salesHistory(t, 10, 15000)
	h.step(wire.Command{Op: "limit", ID: "B", Amount: 1_000_000_000_001}, "invalid")
	h.step(wire.Command{Op: "tariff", ID: "A", SKU: "X", Kind: "EUR", Amount: 10, Units: 1, Day: 90}, "ok")
	for _, id := range []string{"Z", "D"} {
		h.step(wire.Command{Op: "deal", ID: id, Ref: "B", SKU: "X", Amount: 9, Units: 1, Day: 90}, "ok")
	}
	h.step(wire.Command{Op: "promotion", ID: "P", SKU: "X", Kind: "EUR", Amount: 7, Tax: 5000, Day: 90}, "ok")
	for _, id := range []string{"Q", "Q2"} {
		h.step(wire.Command{Op: "quote", ID: id, Ref: "B", SKU: "X", Site: "W", Units: 1, Tax: 1250, Key: "P", Day: 90}, "ok")
		h.check(wire.Command{Op: "offer", ID: id}, id, "B:X:W:1:A:D:P:9:5:1:5:R:8:90:open")
	}
	h.step(wire.Command{Op: "retire", ID: "A"}, "ok")
	h.step(wire.Command{Op: "limit", ID: "B", Amount: 7}, "ok")
	first := wire.Command{Op: "sale", ID: "S", Ref: "Q", Actor: "a"}
	second := wire.Command{Op: "sale", ID: "U", Ref: "Q2", Actor: "a"}
	h.step(first, "credit")
	h.step(wire.Command{Op: "limit", ID: "B", Amount: 8}, "ok")
	h.step(first, "ok")
	h.step(wire.Command{Op: "limit", ID: "B", Amount: 7}, "exposure")
	h.step(second, "quota")
	h.step(wire.Command{Op: "quote", ID: "Q3", Ref: "B", SKU: "X", Site: "W", Units: 1, Key: "P", Day: 90}, "ok")
	h.check(wire.Command{Op: "offer", ID: "Q3", Version: 1}, "Q3", "B:X:W:1:T:Z:P:9:2:0:7")
	w := salesPeers(t, h)
	h.step(wire.Command{Op: "allocate", ID: "S"}, "deferred")
	h.step(wire.Command{Op: "allocate", ID: "S"}, "ok")
	h.step(wire.Command{Op: "recall", ID: "S", Actor: "a"}, "forbidden")
	h.step(wire.Command{Op: "recall", ID: "S", Actor: "b"}, "ok")
	h.step(wire.Command{Op: "pick", ID: "S", Actor: "b"}, "conflict")
	h.step(wire.Command{Op: "cancel", ID: "S"}, "deferred")
	h.step(second, "quota")
	h.step(wire.Command{Op: "cancel", ID: "S"}, "ok")
	h.peer = nil
	h.step(wire.Command{Op: "cancel", ID: "S"}, "ok")
	w.check(wire.Command{Op: "reservation", ID: "S~S"}, "S~S", "W:X:1:cancelled")
	h.check(wire.Command{Op: "quota", ID: "D"}, "D", "B:X:9:1:1:90")
	h.check(wire.Command{Op: "pool", ID: "P"}, "P", "X:EUR:7:5000:7:90")
	h.step(second, "ok")
}

// Lose the first successful acknowledgment of each step, after peer commit.
func salesPeers(t *testing.T, h *history) *history {
	t.Helper()
	w := &history{t: t, run: warehouse}
	m := &history{t: t, run: merchant}
	w.step(wire.Command{Op: "site", ID: "W", Units: 10000}, "ok")
	w.step(wire.Command{Op: "receive", ID: "R", Site: "W", SKU: "X", Units: 10000}, "ok")
	lost := map[string]bool{}
	h.peer = func(service string, c wire.Command) wire.Result {
		if c.ID != "S~S" {
			t.Fatalf("unexpected peer ID %q", c.ID)
		}
		var r wire.Result
		switch service {
		case "warehouse":
			w.state, r = warehouse(w.state, c, nil)
		case "merchant":
			m.state, r = merchant(m.state, c, nil)
		case "carrier":
			if c != (wire.Command{Op: "book", ID: "S~S", Ref: "B", Site: "W", Units: 1}) && c != (wire.Command{Op: "track", ID: "S~S"}) {
				t.Fatalf("unexpected carrier call %+v", c)
			}
			r = result("ok")
		default:
			t.Fatalf("unexpected peer %s", service)
		}
		if r.Code == "ok" && !lost[c.Op] {
			lost[c.Op] = true
			return result("lost")
		}
		return r
	}
	return w
}

func TestSalesSettlementAndCollections(t *testing.T) {
	h := salesHistory(t, 4, 12500)
	h.step(wire.Command{Op: "quote", ID: "Q", Ref: "B", SKU: "X", Site: "W", Units: 1, Day: 90}, "ok")
	h.step(wire.Command{Op: "rate", ID: "FX", Kind: "EUR", Amount: 15000}, "ok")
	h.step(wire.Command{Op: "sale", ID: "S", Ref: "Q", Actor: "a"}, "ok")
	w := salesPeers(t, h)
	for _, op := range []string{"allocate", "ship", "route", "prove", "export"} {
		if op == "ship" {
			h.step(wire.Command{Op: "pick", ID: "S", Actor: "b"}, "ok")
		}
		c := wire.Command{Op: op, ID: "S"}
		h.step(c, "deferred")
		h.step(c, "ok")
		peer := h.peer
		h.peer = nil
		h.step(c, "ok")
		h.peer = peer
	}
	w.check(wire.Command{Op: "stock", Site: "W", SKU: "X"}, "X", "9999:0:0:0:1:open")
	h.step(wire.Command{Op: "bill", ID: "I", Ref: "S", Actor: "b"}, "forbidden")
	h.step(wire.Command{Op: "bill", ID: "I", Ref: "S", Actor: "c"}, "ok")
	h.step(wire.Command{Op: "clock", Day: 3}, "ok")
	h.step(wire.Command{Op: "deposit", ID: "R", Ref: "B", Amount: 7, Actor: "d"}, "ok")
	h.step(wire.Command{Op: "apply", ID: "A", Ref: "I", Key: "R", Units: 2, Actor: "e"}, "ok")
	h.check(wire.Command{Op: "allocation", ID: "A"}, "A", "I:R:2:3:3:FX:e")
	h.step(wire.Command{Op: "statement", ID: "H", Ref: "B"}, "ok")
	h.step(wire.Command{Op: "chase", ID: "C", Ref: "I", Day: 4, Actor: "f"}, "ok")
	h.step(wire.Command{Op: "clock", Day: 5}, "ok")
	h.step(wire.Command{Op: "review", ID: "C"}, "ok")
	h.step(wire.Command{Op: "apply", ID: "B", Ref: "I", Key: "R", Units: 2, Actor: "e"}, "ok")
	h.check(wire.Command{Op: "allocation", ID: "B"}, "B", "I:R:2:2:3:FX:e")
	h.check(wire.Command{Op: "account", ID: "B"}, "B", "EUR:1000000000000:1:blocked:0:0:1")
	h.check(wire.Command{Op: "history", ID: "H"}, "H", "B:3:2:2:0:4")
	h.check(wire.Command{Op: "receivable", ID: "I"}, "I", "S:B:4:5:2:4:5:6:paid")
}

func TestSalesMaximumPrincipal(t *testing.T) {
	h := salesHistory(t, 100000, 50000)
	q := wire.Command{Op: "quote", ID: "Q", Ref: "B", SKU: "X", Site: "W", Units: 10001, Day: 90, Tax: 10000}
	h.step(q, "invalid")
	q.Units = 10000
	h.step(q, "ok")
	h.check(wire.Command{Op: "offer", ID: "Q"}, "Q", "B:X:W:10000:T:-:-:1000000000:0:1000000000:2000000000:R:10000000000:90:open")
	if got := roundedShare(10_000_000_000, 2_000_000_000, 2_000_000_000); got != 10_000_000_000 {
		t.Fatalf("full principal %d", got)
	}
}
