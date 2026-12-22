package main

import (
	"bytes"
	"network/wire"
	"testing"
)

type fleetHistory struct {
	t     *testing.T
	state []byte
	call  wire.Call
}

func (h *fleetHistory) check(c wire.Command, code string, rows ...string) {
	h.t.Helper()
	next, r := fleet(h.state, c, h.call)
	if r.Code != code || (len(rows) == 0 && r.Rows != nil) || (len(rows) > 0 && (len(r.Rows) != 1 || r.Rows[rows[0]] != rows[1])) {
		h.t.Fatalf("%+v got %+v, want %s %v", c, r, code, rows)
	}
	if (r.Rows != nil || code != "ok") && !bytes.Equal(next, h.state) {
		h.t.Fatal("snapshot changed on query or rejection")
	}
	h.state = next
}
func (h *fleetHistory) ok(cmds ...wire.Command) {
	h.t.Helper()
	for _, c := range cmds {
		h.check(c, "ok")
	}
}

func fleetFixture(t *testing.T) *fleetHistory {
	h := &fleetHistory{t: t}
	h.ok(wire.Command{Op: "terminal", ID: "A", Kind: "cold", Units: 4},
		wire.Command{Op: "terminal", ID: "B", Kind: "cold", Units: 4},
		wire.Command{Op: "lane", ID: "L", Site: "A", Ref: "B", Day: 1, Amount: 1, Tax: 100},
		wire.Command{Op: "vehicle", ID: "V", Kind: "cold", Units: 1000, Amount: 2},
		wire.Command{Op: "license", ID: "D", Kind: "local", Day: 100, Units: 200})
	return h
}

func TestFleetPathOrder(t *testing.T) {
	h := fleetFixture(t)
	h.ok(wire.Command{Op: "terminal", ID: "C", Kind: "cold", Units: 2},
		wire.Command{Op: "lane", ID: "Z", Site: "B", Ref: "C", Day: 1, Amount: 2, Tax: 20},
		wire.Command{Op: "lane", ID: "L1", Site: "A", Ref: "C", Day: 2, Amount: 3, Tax: 1},
		wire.Command{Op: "lane", ID: "N", Site: "A", Ref: "C", Day: 3, Amount: 1, Tax: 2})
	path := wire.Command{Op: "path", Site: "A", Ref: "C", Kind: "cold"}
	h.check(path, "ok", "A", "2:3:120:L,Z")
	h.ok(wire.Command{Op: "embargo", ID: "Z"})
	h.check(path, "ok", "A", "2:3:1:L1")
	h.ok(wire.Command{Op: "lane", ID: "Y", Site: "A", Ref: "C", Day: 2, Amount: 2, Tax: 12})
	h.check(path, "ok", "A", "2:2:12:Y")
}

func runFleetTrip(id string, day int) wire.Command {
	return wire.Command{Op: "run", ID: id, Ref: "L", Key: "V", Actor: "D", Day: day}
}

func TestFleetCalendar(t *testing.T) {
	h := fleetFixture(t)
	h.ok(runFleetTrip("late", 7), runFleetTrip("mid", 4))
	h.check(runFleetTrip("early", 1), "hours")
	h.check(runFleetTrip("busy", 3), "busy")
	h.ok(wire.Command{Op: "withdraw", ID: "late"}, runFleetTrip("early", 1), runFleetTrip("later", 8))
	h.check(wire.Command{Op: "schedule", ID: "D"}, "ok", "D", "local:100:200:200:1")
}

func TestFleetCustodyAndRecovery(t *testing.T) {
	h := fleetFixture(t)
	h.ok(runFleetTrip("T", 1))
	var warehouseState []byte
	warehouseOK := func(c wire.Command) {
		next, r := warehouse(warehouseState, c, nil)
		if r.Code != "ok" {
			t.Fatal(c, r)
		}
		warehouseState = next
	}
	warehouseOK(wire.Command{Op: "site", ID: "A", Units: 10})
	warehouseOK(wire.Command{Op: "site", ID: "B", Units: 10})
	warehouseOK(wire.Command{Op: "receive", ID: "p", Site: "A", SKU: "item", Units: 5})
	var lose bool
	h.call = func(service string, c wire.Command) wire.Result {
		if service != "warehouse" || c.ID != "W~a" && c.ID != "W~b" {
			t.Fatal(service, c)
		}
		next, r := warehouse(warehouseState, c, nil)
		warehouseState = next
		if lose {
			return wire.Result{Code: "lost"}
		}
		return r
	}
	retry := func(op, id string) {
		c := wire.Command{Op: op, ID: id}
		lose = true
		h.check(c, "deferred")
		lose = false
		h.ok(c)
		call := h.call
		h.call = nil
		h.ok(c)
		h.call = call
	}
	for _, id := range []string{"b", "a"} {
		h.ok(wire.Command{Op: "freight", ID: id, Ref: "T", SKU: "item", Kind: "cold", Units: 2, Amount: 3, Tax: 100, Day: 2}, wire.Command{Op: "commit", ID: id})
		h.check(wire.Command{Op: "cancel", ID: id}, "conflict")
		retry("reserve", id)
		retry("load", id)
	}
	h.ok(wire.Command{Op: "depart", ID: "T", Actor: "D"}, wire.Command{Op: "advance", Day: 2},
		wire.Command{Op: "reading", ID: "s", Ref: "T", Day: 2, Amount: 19},
		wire.Command{Op: "reading", ID: "q", Ref: "T", Day: 2, Amount: 80})
	arrive := wire.Command{Op: "arrive", ID: "T", Actor: "r"}
	h.check(arrive, "gap")
	h.ok(wire.Command{Op: "reading", ID: "p", Ref: "T", Day: 1, Amount: 20}, arrive, wire.Command{Op: "advance", Day: 5})
	h.check(wire.Command{Op: "climate", ID: "T"}, "ok", "T", "3:2:1:19:80")
	h.ok(wire.Command{Op: "unload", ID: "a", Units: 1, Actor: "x"}, wire.Command{Op: "unload", ID: "b", Actor: "x"})
	h.check(wire.Command{Op: "handling", ID: "B", Day: 5}, "ok", "B", "4:4:0")
	h.check(wire.Command{Op: "cargo", ID: "a"}, "ok", "a", "T:item:2:6:quarantined:1:0:5:x:-")
	h.check(wire.Command{Op: "test", ID: "a", Actor: "x", Kind: "salvage"}, "forbidden")
	h.ok(wire.Command{Op: "test", ID: "a", Actor: "y", Kind: "salvage"}, wire.Command{Op: "test", ID: "b", Actor: "y", Kind: "destroy"})
	h.check(wire.Command{Op: "finish", ID: "T"}, "waiting")
	retry("receive", "a")
	_, r := warehouse(warehouseState, wire.Command{Op: "stock", Site: "B", SKU: "item"}, nil)
	if r.Rows["item"] != "1:0:0:0:9:open" {
		t.Fatal(r)
	}
	h.ok(wire.Command{Op: "finish", ID: "T"})
	h.check(wire.Command{Op: "cost", ID: "a"}, "ok", "a", "100:100:3:3:103")
	h.check(wire.Command{Op: "cost", ID: "b"}, "ok", "b", "101:200:3:0:200")
	h.ok(wire.Command{Op: "claim", ID: "C", Ref: "a", Actor: "f", Amount: 3}, wire.Command{Op: "seal", ID: "S", Ref: "B"})
	h.check(wire.Command{Op: "settle", ID: "C", Actor: "f", Amount: 95}, "forbidden")
	h.ok(wire.Command{Op: "settle", ID: "C", Actor: "i", Amount: 95})
	h.check(wire.Command{Op: "economics", ID: "T"}, "ok", "T", "201:303:100:95:409")
	h.check(wire.Command{Op: "statement", ID: "S"}, "ok", "S", "B:5:1:201:303:100:0:504")
	h.check(wire.Command{Op: "statement", ID: "S", Version: 1}, "ok", "S", "B:5:1:201:303")
}
