package main

import (
	"bytes"
	"network/wire"
	"reflect"
	"testing"
)

type commandHistory struct {
	t      *testing.T
	handle wire.Handler
	state  []byte
	call   wire.Call
}

func (h *commandHistory) expect(c wire.Command, code string, rows map[string]string) {
	h.t.Helper()
	next, r := h.handle(h.state, c, h.call)
	if code != r.Code || !reflect.DeepEqual(rows, r.Rows) {
		h.t.Fatalf("%+v: got %+v want %s %v", c, r, code, rows)
	}
	if (code != "ok" || rows != nil) && !bytes.Equal(next, h.state) {
		h.t.Fatal("unexpected write", c)
	}
	h.state = next
}

func (h *commandHistory) ok(cmds ...wire.Command) {
	h.t.Helper()
	for _, c := range cmds {
		h.expect(c, "ok", nil)
	}
}

func (h *commandHistory) read(op, id, value string) {
	h.t.Helper()
	h.expect(wire.Command{Op: op, ID: id}, "ok", map[string]string{id: value})
}

func newSchedulerHistory(t *testing.T) *commandHistory {
	h := &commandHistory{t: t, handle: scheduler}
	h.ok(wire.Command{Op: "lane", ID: "L", Units: 1, Amount: 2, Day: 2, Tax: 10},
		wire.Command{Op: "run", ID: "R", Ref: "L", Actor: "owner"},
		wire.Command{Op: "register", ID: "W", Ref: "L", Kind: "all", Day: 20},
		wire.Command{Op: "register", ID: "X", Ref: "L", Kind: "payment", Day: 40},
		wire.Command{Op: "task", ID: "Z", Ref: "R", Kind: "payment", Key: "P:bill", Amount: 4, Day: 1})
	return h
}

func TestSchedulerPriorityAndBlocking(t *testing.T) {
	h := newSchedulerHistory(t)
	for _, id := range []string{"a", "A", "B"} {
		h.ok(wire.Command{Op: "task", ID: id, Ref: "R", Kind: "sale", Key: id, Amount: 5, Day: 4})
	}
	h.ok(wire.Command{Op: "depend", ID: "B", Ref: "Z"}, wire.Command{Op: "publish", ID: "R", Actor: "owner"}, wire.Command{Op: "advance", Day: 4})
	h.read("next", "W", "Z:5:1")
	h.expect(wire.Command{Op: "claim", ID: "l", Actor: "W", Ref: "A"}, "priority", nil)
	h.ok(wire.Command{Op: "claim", ID: "l", Actor: "W", Ref: "Z"}, wire.Command{Op: "fail", ID: "l", Kind: "permanent", Actor: "W"})
	h.read("next", "W", "A:5:4")
	h.expect(wire.Command{Op: "impact", ID: "Z"}, "ok", map[string]string{"B": "waiting:1:1"})
	h.expect(wire.Command{Op: "next", ID: "X"}, "empty", nil)
	h.expect(wire.Command{Op: "redrive", ID: "Z", Actor: "W", Day: 4}, "forbidden", nil)
	h.ok(wire.Command{Op: "redrive", ID: "Z", Actor: "other", Day: 4})
	h.read("job", "Z", "R:payment:P~bill:waiting:4:0:1:-")
}

func TestSchedulerFencingAndLostReply(t *testing.T) {
	h := newSchedulerHistory(t)
	h.ok(wire.Command{Op: "publish", ID: "R", Actor: "owner"}, wire.Command{Op: "claim", ID: "a", Actor: "W", Ref: "Z"}, wire.Command{Op: "pause", ID: "L"}, wire.Command{Op: "renew", ID: "a", Actor: "W"}, wire.Command{Op: "advance", Day: 4})
	h.expect(wire.Command{Op: "reap", ID: "a"}, "early", nil)
	h.expect(wire.Command{Op: "renew", ID: "a", Actor: "W"}, "limit", nil)
	calls := 0
	h.call = func(peer string, c wire.Command) wire.Result {
		if peer != "merchant" || c != (wire.Command{Op: "send", ID: "P:bill"}) {
			t.Fatal(peer, c)
		}
		calls++
		if calls == 1 {
			return wire.Result{Code: "lost"}
		}
		return wire.Result{Code: "ok"}
	}
	deliver := wire.Command{Op: "deliver", ID: "a", Actor: "W"}
	h.expect(deliver, "deferred", nil)
	h.ok(wire.Command{Op: "resume", ID: "L"}, wire.Command{Op: "advance", Day: 6})
	h.expect(deliver, "expired", nil)
	h.expect(wire.Command{Op: "next", ID: "W"}, "busy", nil)
	h.expect(wire.Command{Op: "next", ID: "X"}, "capacity", nil)
	h.expect(wire.Command{Op: "cancel", ID: "R", Actor: "owner"}, "busy", nil)
	h.ok(wire.Command{Op: "reap", ID: "a"}, wire.Command{Op: "snapshot", ID: "cut", Ref: "L"})
	h.read("job", "Z", "R:payment:P~bill:waiting:7:1:0:-")
	h.ok(wire.Command{Op: "advance", Day: 7}, wire.Command{Op: "claim", ID: "b", Actor: "X", Ref: "Z"})
	h.expect(deliver, "conflict", nil)
	deliver.ID, deliver.Actor = "b", "X"
	h.ok(deliver, wire.Command{Op: "suspend", ID: "X"}, wire.Command{Op: "advance", Day: 41}, deliver)
	if calls != 2 {
		t.Fatal(calls)
	}
	h.read("history", "cut", "L:6:1:0:1:0:0:6:0")
	h.read("progress", "R", "L:owner:complete:0:0:0:1:0")
	h.read("lease", "a", "Z:W:1:4:1:expired:6")
}
