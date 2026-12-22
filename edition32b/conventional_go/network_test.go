package main

import (
	"bytes"
	"testing"

	"network/wire"
)

type history struct {
	t     *testing.T
	run   func([]byte, wire.Command, wire.Call) ([]byte, wire.Result)
	state []byte
	peer  wire.Call
}

func (h *history) step(c wire.Command, code string) map[string]string {
	h.t.Helper()
	before := bytes.Clone(h.state)
	calls := 0
	next, reply := h.run(h.state, c, func(service string, req wire.Command) wire.Result {
		calls++
		if calls > 1 || h.peer == nil {
			h.t.Fatalf("unexpected call %s %+v", service, req)
		}
		return h.peer(service, req)
	})
	if reply.Code != code {
		h.t.Fatalf("%+v got %q, want %q", c, reply.Code, code)
	}
	if (code != "ok" || reply.Rows != nil) && !bytes.Equal(before, next) {
		h.t.Fatalf("%+v changed the snapshot", c)
	}
	h.state = next
	return reply.Rows
}

func (h *history) check(c wire.Command, key, want string) {
	h.t.Helper()
	rows := h.step(c, "ok")
	if len(rows) != 1 || rows[key] != want {
		h.t.Fatalf("%+v returned %v, want %s=%s", c, rows, key, want)
	}
}

func TestReturnAfterLostDock(t *testing.T) {
	w := &history{t: t, run: warehouse}
	m := &history{t: t, run: merchant}
	w.step(wire.Command{Op: "site", ID: "A", Units: 3}, "ok")
	m.step(wire.Command{Op: "order", ID: "O", SKU: "X", Units: 3, Amount: 4, Tax: 2}, "ok")
	req := wire.Command{Op: "request", ID: "R", Ref: "O", Site: "A", Actor: "a", Units: 1}
	m.step(req, "dust")
	req.Units = 2
	m.step(req, "ok")
	m.check(wire.Command{Op: "entitlement", ID: "O"}, "O", "X:3:1:4:2")
	m.step(wire.Command{Op: "label", ID: "S", Ref: "R", Actor: "a"}, "ok")
	collect := wire.Command{Op: "collect", ID: "R"}
	m.step(collect, "waiting")
	m.peer = func(service string, c wire.Command) wire.Result {
		if service != "carrier" || c != (wire.Command{Op: "book", ID: "S", Ref: "R", Site: "A", Units: 2}) {
			t.Fatalf("wrong carrier request %s %+v", service, c)
		}
		return wire.Result{Code: "ok"}
	}
	m.step(wire.Command{Op: "tender", ID: "S"}, "ok")
	m.peer = func(service string, c wire.Command) wire.Result {
		if service != "carrier" || c != (wire.Command{Op: "track", ID: "S"}) {
			t.Fatalf("wrong tracking request %s %+v", service, c)
		}
		return wire.Result{Code: "ok"}
	}
	m.step(wire.Command{Op: "track", ID: "S"}, "ok")
	lose := true
	m.peer = func(service string, c wire.Command) wire.Result {
		if service != "warehouse" {
			t.Fatalf("wrong service %s", service)
		}
		rows := w.step(c, "ok")
		if lose {
			lose = false
			return wire.Result{Code: "lost"}
		}
		return wire.Result{Code: "ok", Rows: rows}
	}
	m.step(collect, "deferred")
	w.step(wire.Command{Op: "restrict", ID: "A", Kind: "frozen"}, "ok")
	w.step(wire.Command{Op: "inspect", ID: "R", Kind: "scrap", Actor: "b"}, "ok")
	m.step(collect, "ok")
	m.step(wire.Command{Op: "confirm", ID: "R", Actor: "b"}, "forbidden")
	m.step(wire.Command{Op: "confirm", ID: "R", Actor: "c"}, "ok")
	m.step(req, "ok")
	m.check(wire.Command{Op: "return", ID: "R"}, "R", "O:A:2:2:1:approved:scrap:a:b:c")
	w.check(wire.Command{Op: "stock", Site: "A", SKU: "X"}, "X", "0:0:0:2:3:frozen")
	m.step(wire.Command{Op: "fund", ID: "D", Amount: 2}, "ok")
	m.step(wire.Command{Op: "refund", ID: "P", Ref: "R", Actor: "c"}, "forbidden")
	m.step(wire.Command{Op: "refund", ID: "P", Ref: "R", Actor: "d"}, "ok")
	m.check(wire.Command{Op: "payment", ID: "P", Version: 1}, "P", "refund:R:2:1:held")
	m.step(wire.Command{Op: "void", ID: "P", Actor: "d"}, "ok")
	m.check(wire.Command{Op: "return", ID: "R", Version: 1}, "R", "O:A:2:2:1:approved")
}

func TestStatementBeforeReconciliation(t *testing.T) {
	m := &history{t: t, run: merchant}
	m.step(wire.Command{Op: "fund", ID: "F", Amount: 15}, "ok")
	m.step(wire.Command{Op: "payout", ID: "P", Amount: 10, Actor: "a"}, "ok")
	m.step(wire.Command{Op: "authorize", ID: "P", Actor: "b"}, "ok")
	m.peer = func(service string, c wire.Command) wire.Result {
		if service != "bank" || c != (wire.Command{Op: c.Op, ID: "P", Amount: 10, Kind: "payout"}) {
			t.Fatalf("wrong bank request %s %+v", service, c)
		}
		if c.Op == "send" {
			return wire.Result{Code: "lost"}
		}
		return wire.Result{Code: "ok"}
	}
	m.step(wire.Command{Op: "send", ID: "P", Amount: 200}, "deferred")
	m.check(wire.Command{Op: "balance"}, "cash", "15:10:5:0:0:1")
	m.step(wire.Command{Op: "statement", ID: "L", Ref: "P", Amount: 9, Actor: "c"}, "ok")
	m.step(wire.Command{Op: "reconcile", ID: "P"}, "ok")
	m.peer = nil
	m.step(wire.Command{Op: "send", ID: "P"}, "ok")
	m.step(wire.Command{Op: "close", Day: 1}, "disputed")
	m.step(wire.Command{Op: "correct", ID: "L", Amount: 10, Actor: "d"}, "ok")
	m.check(wire.Command{Op: "line", ID: "L"}, "L", "P:9:corrected:c:d:10:1")
	m.step(wire.Command{Op: "close", Day: 1}, "ok")
	m.step(wire.Command{Op: "reverse", ID: "P", Actor: "d"}, "ok")
	m.step(wire.Command{Op: "amend", ID: "C", Day: 1, Ref: "P", Amount: -10, Actor: "d"}, "ok")
	m.step(wire.Command{Op: "amend", ID: "D", Day: 1, Ref: "P", Amount: -1, Actor: "d"}, "invalid")
	m.step(wire.Command{Op: "close", Day: 2}, "ok")
	m.check(wire.Command{Op: "book", Day: 1, Version: 1}, "1", "10:0:5:0")
	m.check(wire.Command{Op: "book", Day: 1}, "1", "10:0:5:0:0")
	m.check(wire.Command{Op: "book", Day: 2}, "2", "0:0:15:0:-10")
}

func TestReservedStockCannotMove(t *testing.T) {
	w := &history{t: t, run: warehouse}
	w.step(wire.Command{Op: "site", ID: "A", Units: 8}, "ok")
	w.step(wire.Command{Op: "site", ID: "B", Units: 4}, "ok")
	w.step(wire.Command{Op: "receive", ID: "I", Site: "A", SKU: "X", Units: 8}, "ok")
	w.step(wire.Command{Op: "reserve", ID: "R", Site: "A", SKU: "X", Units: 5}, "ok")
	w.step(wire.Command{Op: "move", Site: "A", Ref: "B", SKU: "X", Units: 4}, "shortage")
	w.step(wire.Command{Op: "move", Site: "A", Ref: "B", SKU: "X", Units: 3}, "ok")
	w.step(wire.Command{Op: "dispatch", ID: "R"}, "ok")
	w.check(wire.Command{Op: "stock", Site: "A", SKU: "X"}, "X", "0:0:0:0:8:open")
	w.check(wire.Command{Op: "stock", Site: "B", SKU: "X"}, "X", "3:0:0:0:1:open")
}
