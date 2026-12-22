package main

import (
	"strconv"
	"testing"

	"network/wire"
)

func depotHistory(t *testing.T) *history {
	h := &history{t: t, run: service, peer: func(to string, c wire.Command) wire.Result {
		if to != "merchant" || c != (wire.Command{Op: "entitlement", ID: "S~1"}) {
			t.Fatalf("unexpected %s %+v", to, c)
		}
		return row(c.ID, "X", 1, 1, 50, 0)
	}}
	h.step(wire.Command{Op: "policy", ID: "P", SKU: "X", Amount: 100, Units: 2, Day: 2, Tax: 10}, "ok")
	h.step(wire.Command{Op: "enroll", ID: "D", Ref: "S~1", Key: "P", Actor: "A"}, "ok")
	return h
}

func TestServiceEligibility(t *testing.T) {
	h := depotHistory(t)
	open := wire.Command{Op: "ticket", ID: "T", Ref: "D", Site: "B", Actor: "A"}
	entitled := h.peer
	h.peer = func(string, wire.Command) wire.Result { return row("S~1", "X", 1, 0, 50, 0) }
	h.step(open, "review")
	h.peer = entitled
	h.step(wire.Command{Op: "advance", Day: 3}, "ok")
	h.step(open, "ok")
	h.step(wire.Command{Op: "transfer", ID: "D", Actor: "A", Ref: "Z"}, "busy")
	h.check(wire.Command{Op: "case", ID: "T", Version: 1}, "T", "D:A:B:3:-:1:open")
	h.step(wire.Command{Op: "diagnose", ID: "T", Actor: "N", Kind: "damage", Amount: 50}, "ok")
	h.check(wire.Command{Op: "estimate", ID: "T"}, "T", "50:0:50")
	h.step(wire.Command{Op: "cancel", ID: "T", Actor: "A"}, "ok")
	h.step(wire.Command{Op: "advance", Day: 4}, "ok")
	open.ID = "U"
	h.step(open, "ok")
	h.check(wire.Command{Op: "case", ID: "U"}, "U", "D:A:B:4:-:0:open:-:-:0")
	h.step(wire.Command{Op: "cancel", ID: "U", Actor: "A"}, "ok")
	h.step(wire.Command{Op: "retiredevice", ID: "D", Actor: "A"}, "ok")
	h.step(wire.Command{Op: "enroll", ID: "E", Ref: "S~1", Key: "P", Actor: "A"}, "shortage")
}

func TestServiceRecallLimits(t *testing.T) {
	h := depotHistory(t)
	h.step(wire.Command{Op: "recall", ID: "R", SKU: "X", Site: "B", Day: 1}, "ok")
	h.step(wire.Command{Op: "ticket", ID: "T", Ref: "D", Site: "B", Actor: "A", Key: "R"}, "ok")
	h.step(wire.Command{Op: "lift", ID: "R"}, "ok")
	h.step(wire.Command{Op: "diagnose", ID: "T", Actor: "N", Kind: "damage", Amount: 1_000_000}, "ok")
	part := wire.Command{Op: "part", ID: "X", Ref: "T", Units: 10_001, Amount: 100_000, SKU: "Y"}
	h.step(part, "invalid")
	part.Units = 10_000
	for i := 0; i < 20; i++ {
		part.ID = strconv.Itoa(i)
		h.step(part, "ok")
	}
	h.check(wire.Command{Op: "estimate", ID: "T"}, "T", "20001000000:20001000000:0")
	for i := 0; i < 20; i++ {
		h.step(wire.Command{Op: "remove", ID: strconv.Itoa(i)}, "ok")
	}
	part.ID = "extra"
	h.step(part, "limit")
	h.step(wire.Command{Op: "consent", ID: "T", Actor: "A"}, "ok")
	h.step(wire.Command{Op: "bench", ID: "V", Site: "B", Day: 1, Actor: "M", Units: 1}, "ok")
	h.step(wire.Command{Op: "schedule", ID: "T", Ref: "V"}, "ok")
	h.step(wire.Command{Op: "complete", ID: "T", Actor: "M"}, "ok")
	h.check(wire.Command{Op: "device", ID: "D"}, "D", "S~1:P:A:1:3:active:0:100:T")
	h.check(wire.Command{Op: "bulletin", ID: "R"}, "R", "X:B:1:lifted:1")
}

func TestServiceRepairAndRecovery(t *testing.T) {
	h := depotHistory(t)
	h.step(wire.Command{Op: "ticket", ID: "T", Ref: "D", Site: "B", Actor: "A"}, "ok")
	h.step(wire.Command{Op: "diagnose", ID: "T", Actor: "N", Kind: "failure", Amount: 40}, "ok")
	h.step(wire.Command{Op: "part", ID: "P", Ref: "T", Units: 2, Amount: 50, SKU: "Y"}, "ok")
	h.step(wire.Command{Op: "consent", ID: "T", Actor: "A", Amount: 40}, "ok")
	h.step(wire.Command{Op: "bench", ID: "V", Site: "B", Day: 1, Actor: "M", Units: 1}, "ok")
	h.step(wire.Command{Op: "schedule", ID: "T", Ref: "V"}, "ok")
	w := &history{t: t, run: warehouse}
	w.step(wire.Command{Op: "site", ID: "B", Units: 2}, "ok")
	w.step(wire.Command{Op: "receive", Site: "B", ID: "I", SKU: "Y", Units: 2}, "ok")
	for _, step := range []struct {
		cmd, req wire.Command
		retry    string
	}{
		{wire.Command{Op: "reserve", ID: "P"}, wire.Command{Op: "reserve", ID: "R~P", Site: "B", SKU: "Y", Units: 2}, "duplicate"},
		{wire.Command{Op: "install", ID: "P", Actor: "M"}, wire.Command{Op: "dispatch", ID: "R~P"}, "conflict"},
	} {
		lost := true
		h.peer = func(to string, c wire.Command) wire.Result {
			if to != "warehouse" || c != step.req {
				t.Fatalf("unexpected %s %+v", to, c)
			}
			if lost {
				w.step(c, "ok")
				lost = false
				return result("lost")
			}
			w.step(c, step.retry)
			return result(step.retry)
		}
		h.step(step.cmd, "deferred")
		h.step(step.cmd, "ok")
		h.peer = nil
		h.step(step.cmd, "ok")
		h.step(wire.Command{Op: "reschedule", ID: "T", Ref: "V"}, "conflict")
	}
	h.step(wire.Command{Op: "complete", ID: "T", Actor: "M"}, "ok")
	h.step(wire.Command{Op: "release", ID: "T"}, "balance")
	h.step(wire.Command{Op: "payment", ID: "X", Ref: "T", Actor: "C", Amount: 40}, "ok")
	h.peer = func(to string, c wire.Command) wire.Result {
		if to != "carrier" || c != (wire.Command{Op: "book", ID: "R~T", Ref: "D", Site: "B", Units: 1}) {
			t.Fatalf("unexpected %s %+v", to, c)
		}
		return result("ok")
	}
	h.step(wire.Command{Op: "release", ID: "T"}, "ok")
	h.peer = func(to string, c wire.Command) wire.Result {
		if to != "carrier" || c != (wire.Command{Op: "track", ID: "R~T"}) {
			t.Fatalf("unexpected %s %+v", to, c)
		}
		return result("ok")
	}
	h.step(wire.Command{Op: "close", ID: "T"}, "ok")
	h.peer = nil
	h.step(wire.Command{Op: "advance", Day: 31}, "ok")
	h.step(wire.Command{Op: "file", ID: "F", Ref: "T", Actor: "L"}, "ok")
	h.step(wire.Command{Op: "assess", ID: "F", Actor: "J", Amount: 20}, "ok")
	h.step(wire.Command{Op: "snapshot", ID: "S", Site: "B"}, "ok")
	h.check(wire.Command{Op: "invoice", ID: "T"}, "T", "140:100:40:0:0:0")
	h.step(wire.Command{Op: "appeal", ID: "F", Actor: "L"}, "ok")
	h.step(wire.Command{Op: "decide", ID: "F", Actor: "G", Amount: 19}, "invalid")
	h.step(wire.Command{Op: "decide", ID: "F", Actor: "G", Amount: 75}, "ok")
	h.step(wire.Command{Op: "appeal", ID: "F", Actor: "L"}, "conflict")
	h.check(wire.Command{Op: "device", ID: "D"}, "D", "S~1:P:A:1:3:active:1:0:-")
	h.check(wire.Command{Op: "estimate", ID: "T"}, "T", "140:100:40")
	h.check(wire.Command{Op: "invoice", ID: "T"}, "T", "140:100:40:0:75:25")
	h.step(wire.Command{Op: "snapshot", ID: "U", Site: "B"}, "ok")
	h.check(wire.Command{Op: "report", ID: "U"}, "U", "31:1:140:100:40:0:0:75:25")
	h.check(wire.Command{Op: "report", ID: "S"}, "S", "31:1:140:100:40:0:100:0:0")
	h.check(wire.Command{Op: "report", ID: "S", Version: 1}, "S", "31:1:140:100:40:0")
}
