package main

import (
	"strconv"
	"testing"

	"network/wire"
)

func TestPlantRevisionLimits(t *testing.T) {
	h := &history{t: t, run: plant}
	h.step(wire.Command{Op: "recipe", ID: "R", SKU: "Z", Actor: "A", Units: 600}, "ok")
	h.step(wire.Command{Op: "approve", ID: "R", Actor: "A"}, "forbidden")
	h.step(wire.Command{Op: "approve", ID: "R", Actor: "B"}, "empty")
	in := wire.Command{Op: "ingredient", ID: "i", Ref: "R", SKU: "Z", Units: 100, Amount: 100000, Tax: 5000}
	h.step(in, "mismatch")
	for i := 0; i < 16; i++ {
		in.ID, in.SKU = strconv.Itoa(i), strconv.Itoa(i)
		h.step(in, "ok")
	}
	in.ID = "last"
	h.step(in, "mismatch")
	in.SKU = "extra"
	h.step(in, "limit")
	h.step(wire.Command{Op: "approve", ID: "R", Actor: "B"}, "ok")
	rows := h.step(wire.Command{Op: "standard", ID: "R", Units: 1000}, "ok")
	if len(rows) != 16 || rows["0"] != "0:150000:15000000000" {
		t.Fatal(rows)
	}
	h.step(wire.Command{Op: "shift", ID: "S", Site: "F", Actor: "T", Day: 365000, Units: 600000, Amount: 1000000}, "ok")
	plan := wire.Command{Op: "plan", ID: "J", Ref: "R", Key: "S", Day: 365000, Actor: "P", Units: 1000}
	h.step(plan, "ok")
	plan.ID = "K"
	h.step(plan, "capacity")
	h.step(wire.Command{Op: "scrapplan", ID: "J", Actor: "P"}, "ok")
	h.step(plan, "ok")
	h.check(wire.Command{Op: "load", ID: "S"}, "S", "F:T:365000:600000:0:1000000")
	h.step(wire.Command{Op: "advance", Day: 365001}, "stale")
}

func retryPlantDelivery(t *testing.T, h, w *history, cmd, req wire.Command, replay string) {
	t.Helper()
	lost := true
	h.peer = func(to string, c wire.Command) wire.Result {
		if to != "warehouse" || c != req {
			t.Fatalf("unexpected %s %+v", to, c)
		}
		if lost {
			w.step(c, "ok")
			lost = false
			return result("lost")
		}
		w.step(c, replay)
		return result(replay)
	}
	h.step(cmd, "deferred")
	h.step(cmd, "ok")
	h.peer = nil
	h.step(cmd, "ok")
}

func TestPlantCostAndQuality(t *testing.T) {
	h := &history{t: t, run: plant}
	w := &history{t: t, run: warehouse}
	w.step(wire.Command{Op: "site", ID: "F", Units: 198}, "ok")
	w.step(wire.Command{Op: "receive", ID: "P", Site: "F", SKU: "X", Units: 198}, "ok")
	h.step(wire.Command{Op: "recipe", ID: "R", SKU: "Z", Actor: "A", Units: 2}, "ok")
	h.step(wire.Command{Op: "ingredient", ID: "I", Ref: "R", SKU: "X", Units: 1, Amount: 5, Tax: 1}, "ok")
	h.step(wire.Command{Op: "approve", ID: "R", Actor: "B"}, "ok")
	h.step(wire.Command{Op: "shift", ID: "S", Site: "F", Actor: "T", Day: 2, Units: 394, Amount: 3}, "ok")
	h.step(wire.Command{Op: "plan", ID: "J", Ref: "R", Key: "S", Day: 2, Actor: "P", Units: 197}, "ok")
	h.step(wire.Command{Op: "recipe", ID: "N", SKU: "Z", Actor: "A", Units: 1}, "ok")
	h.step(wire.Command{Op: "ingredient", ID: "L", Ref: "N", SKU: "Y", Units: 1, Amount: 9}, "ok")
	h.step(wire.Command{Op: "approve", ID: "N", Actor: "B"}, "ok")
	h.check(wire.Command{Op: "revision", ID: "R"}, "R", "Z:2:A:B:superseded")
	h.check(wire.Command{Op: "need", ID: "J"}, "I", "X:198:0:0")
	for _, id := range []string{"a", "b"} {
		h.step(wire.Command{Op: "slip", ID: id, Ref: "J", Key: "I", Actor: "Lot", Units: 99, Amount: 4}, "ok")
		h.step(wire.Command{Op: "scrapplan", ID: "J", Actor: "P"}, "conflict")
		retryPlantDelivery(t, h, w, wire.Command{Op: "secure", ID: id}, wire.Command{Op: "reserve", ID: "M~" + id, SKU: "X", Site: "F", Units: 99}, "duplicate")
		h.step(wire.Command{Op: "consume", ID: id}, "early")
	}
	if rows := h.step(wire.Command{Op: "trace", ID: "Lot"}, "ok"); rows == nil || len(rows) != 0 {
		t.Fatal(rows)
	}
	h.step(wire.Command{Op: "advance", Day: 2}, "ok")
	for _, id := range []string{"a", "b"} {
		h.step(wire.Command{Op: "start", ID: "J", Actor: "T"}, "materials")
		retryPlantDelivery(t, h, w, wire.Command{Op: "consume", ID: id}, wire.Command{Op: "dispatch", ID: "M~" + id}, "conflict")
	}
	h.check(wire.Command{Op: "need", ID: "J"}, "I", "X:198:198:198")
	h.step(wire.Command{Op: "start", ID: "J", Actor: "T"}, "ok")
	h.step(wire.Command{Op: "pause", ID: "J", Actor: "T", Kind: "power"}, "ok")
	h.step(wire.Command{Op: "advance", Day: 4}, "ok")
	h.check(wire.Command{Op: "disruption", ID: "J"}, "J", "0:0:1:2")
	h.step(wire.Command{Op: "resume", ID: "J", Actor: "B"}, "ok")
	h.step(wire.Command{Op: "finish", ID: "J", Actor: "T", Units: 197, Amount: 400}, "ok")
	h.step(wire.Command{Op: "books", ID: "Before", Site: "F"}, "ok")
	h.step(wire.Command{Op: "sample", ID: "First", Ref: "J", Actor: "D", Units: 49, Tax: 1}, "ok")
	verdict := wire.Command{Op: "verdict", ID: "J", Actor: "V"}
	h.step(verdict, "sample")
	// Branch from the same committed snapshot at the 2% boundary.
	failed := *h
	failed.step(wire.Command{Op: "sample", ID: "Last", Ref: "J", Actor: "E", Units: 1, Tax: 1}, "ok")
	failed.step(verdict, "ok")
	failed.check(wire.Command{Op: "variance", ID: "J"}, "J", "2172:-198:18:1992:0:0:1992:2")
	failed.step(wire.Command{Op: "post", ID: "E", Ref: "J", Actor: "C"}, "ok")
	failed.check(wire.Command{Op: "entry", ID: "E"}, "E", "J:4:C:0:1992:792:1200")
	h.step(wire.Command{Op: "sample", ID: "Last", Ref: "J", Actor: "E", Units: 1}, "ok")
	h.step(wire.Command{Op: "verdict", ID: "J", Actor: "D"}, "forbidden")
	h.step(verdict, "ok")
	h.check(wire.Command{Op: "quality", ID: "J"}, "J", "50:1:V:196:0")
	retryPlantDelivery(t, h, w, wire.Command{Op: "store", ID: "J"}, wire.Command{Op: "receive", ID: "M~J", Site: "F", SKU: "Z", Units: 196}, "duplicate")
	w.check(wire.Command{Op: "stock", Site: "F", SKU: "Z"}, "Z", "196:0:0:0:2:open")
	h.check(wire.Command{Op: "trace", ID: "Lot"}, "J", "Z:198:stocked:196:196")
	h.check(wire.Command{Op: "variance", ID: "J"}, "J", "2172:-198:18:1992:10:32:0:2")
	h.step(wire.Command{Op: "post", ID: "E", Ref: "J", Actor: "V"}, "forbidden")
	h.step(wire.Command{Op: "post", ID: "E", Ref: "J", Actor: "C"}, "ok")
	h.step(wire.Command{Op: "post", ID: "Again", Ref: "J", Actor: "C"}, "duplicate")
	h.step(wire.Command{Op: "books", ID: "After", Site: "F"}, "ok")
	h.check(wire.Command{Op: "report", ID: "Before"}, "Before", "F:4:0:0:0:0:1992")
	h.check(wire.Command{Op: "report", ID: "After"}, "After", "F:4:1992:0:792:1200:0")
	h.check(wire.Command{Op: "report", ID: "After", Version: 1}, "After", "F:4:1992:0:792:1200")
}
