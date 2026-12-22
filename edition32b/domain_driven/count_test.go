package main

import (
	"network/wire"
	"testing"
)

func countingHistory(t *testing.T) (*commandHistory, *commandHistory) {
	warehouseOffice := &commandHistory{t: t, handle: warehouse}
	warehouseOffice.ok(wire.Command{Op: "site", ID: "S", Units: 12}, wire.Command{Op: "receive", Site: "S", ID: "A", SKU: "part", Units: 10}, wire.Command{Op: "reserve", ID: "A", Site: "S", SKU: "part", Units: 4})
	h := &commandHistory{t: t, handle: count}
	h.ok(wire.Command{Op: "policy", ID: "P", SKU: "part", Units: 2, Amount: 50, Day: 3, Tax: 1000}, wire.Command{Op: "register", ID: "L", Site: "S", Ref: "P"})
	h.call = func(peer string, c wire.Command) wire.Result {
		if peer != "warehouse" {
			t.Fatal(peer)
		}
		state, r := warehouse(warehouseOffice.state, c, nil)
		warehouseOffice.state = state
		return r
	}
	h.ok(wire.Command{Op: "open", ID: "A", Ref: "L", Actor: "planner"}, wire.Command{Op: "zone", ID: "B", Ref: "A", Key: "1"})
	return h, warehouseOffice
}

func TestBlindCountAndPostingRecovery(t *testing.T) {
	h, w := countingHistory(t)
	h.expect(wire.Command{Op: "observe", ID: "B", Actor: "planner", Units: -1}, "forbidden", nil)
	h.ok(wire.Command{Op: "observe", ID: "B", Actor: "r", Units: 9})
	h.expect(wire.Command{Op: "zone", ID: "C", Ref: "A", Key: "1"}, "conflict", nil)
	h.expect(wire.Command{Op: "check", ID: "B", Actor: "r", Units: 9}, "forbidden", nil)
	h.ok(wire.Command{Op: "check", ID: "B", Actor: "c", Units: 10})
	h.read("exposure", "A", "1:1:1:0:0")
	h.expect(wire.Command{Op: "resolve", ID: "B", Actor: "c", Units: 8}, "forbidden", nil)
	h.ok(wire.Command{Op: "resolve", ID: "B", Actor: "v", Units: 8}, wire.Command{Op: "submit", ID: "A", Actor: "planner"})
	h.read("tally", "B", "A:1:resolved:9:10:8:r:c:v")
	h.expect(wire.Command{Op: "investigate", ID: "A", Actor: "v", Kind: "loss"}, "forbidden", nil)
	h.expect(wire.Command{Op: "investigate", ID: "A", Actor: "i", Kind: "surplus"}, "mismatch", nil)
	h.ok(wire.Command{Op: "investigate", ID: "A", Actor: "i", Kind: "loss"})
	h.expect(wire.Command{Op: "approve", ID: "A", Actor: "i"}, "forbidden", nil)
	h.ok(wire.Command{Op: "approve", ID: "A", Actor: "s"})
	call := h.call
	h.call = func(peer string, c wire.Command) wire.Result {
		if r := call(peer, c); r.Code != "ok" {
			t.Fatal(r)
		}
		return wire.Result{Code: "lost"}
	}
	post := wire.Command{Op: "post", ID: "A"}
	h.expect(post, "deferred", nil)
	h.expect(wire.Command{Op: "abandon", ID: "A", Actor: "planner"}, "conflict", nil)
	w.read("adjustment", "A", "S:part:10:4:8:s")
	w.ok(wire.Command{Op: "receive", ID: "X", Site: "S", SKU: "part", Units: 1}, wire.Command{Op: "restrict", ID: "S", Kind: "frozen"})
	h.call = call
	h.ok(wire.Command{Op: "advance", Day: 3}, post)
	h.call = nil
	h.ok(post, wire.Command{Op: "seal", ID: "cut", Site: "S"})
	h.read("sheet", "A", "L:planner:1:10:4:applied:8:-2:-100:loss:i:s:3")
	h.read("classify", "L", "S:part:6:-:1:0:2:0")
	h.read("report", "cut", "S:3:1:0:0:0:-100:100:100:0")
	w.expect(wire.Command{Op: "stock", Site: "S", SKU: "part"}, "ok", map[string]string{"part": "9:4:0:0:3:frozen"})
}

func TestReservationDriftRefusesWholePosting(t *testing.T) {
	h, w := countingHistory(t)
	h.ok(wire.Command{Op: "observe", ID: "B", Actor: "r", Units: 11}, wire.Command{Op: "check", ID: "B", Actor: "c", Units: 11}, wire.Command{Op: "submit", ID: "A", Actor: "planner"}, wire.Command{Op: "approve", ID: "A", Actor: "s"})
	w.ok(wire.Command{Op: "cancel", ID: "A"})
	h.ok(wire.Command{Op: "post", ID: "A"}, wire.Command{Op: "seal", Site: "S", ID: "cut"})
	w.expect(wire.Command{Op: "adjustment", ID: "A"}, "missing", nil)
	w.expect(wire.Command{Op: "stock", Site: "S", SKU: "part"}, "ok", map[string]string{"part": "10:0:0:0:2:open"})
	h.read("sheet", "A", "L:planner:1:10:4:obsolete:11:1:50:-:-:s:0")
	h.expect(wire.Command{Op: "open", ID: "new", Ref: "L", Actor: "planner"}, "busy", nil)
	h.ok(wire.Command{Op: "abandon", ID: "A", Actor: "planner"})
	h.read("report", "cut", "S:1:0:1:0:0:0:0:0:0")
	h.expect(wire.Command{Op: "due", Site: "S"}, "ok", map[string]string{"L": "part:1:0:50"})
}
