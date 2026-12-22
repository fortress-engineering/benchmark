package adapter

import (
	"bytes"
	"network/wire"
	"testing"
)

type ledgerHistory struct {
	t        *testing.T
	previous []byte
	peer     wire.Call
}

func (h *ledgerHistory) run(c wire.Command, code string) map[string]string {
	h.t.Helper()
	next, r := Ledger(h.previous, c, h.peer)
	if r.Code != code || (code != "ok" || r.Rows != nil) && !bytes.Equal(h.previous, next) {
		h.t.Fatalf("%+v got %+v want %s with read and rejection isolation", c, r, code)
	}
	h.previous = next
	return r.Rows
}

func (h *ledgerHistory) ok(commands ...wire.Command) {
	h.t.Helper()
	for _, c := range commands {
		if h.run(c, "ok") != nil {
			h.t.Fatal(c)
		}
	}
}

func (h *ledgerHistory) submitted(id string) {
	h.t.Helper()
	h.ok(
		wire.Command{Op: "journal", ID: id, Actor: "p", Day: 1, Ref: "c"},
		wire.Command{Op: "line", ID: id + "z", Ref: id, Key: "E", Amount: 15},
		wire.Command{Op: "line", ID: id + "b", Ref: id, Key: "E", Amount: -5},
		wire.Command{Op: "line", ID: id + "a", Ref: id, Key: "I", Amount: -10},
		wire.Command{Op: "submit", ID: id, Actor: "p"},
	)
}

func accountingFixture(t *testing.T) *ledgerHistory {
	h := &ledgerHistory{t: t}
	for _, kind := range []string{"expense", "income"} {
		h.ok(wire.Command{Op: "group", ID: kind, Kind: kind})
	}
	h.ok(
		wire.Command{Op: "group", ID: "sub", Kind: "expense", Ref: "expense"},
		wire.Command{Op: "account", ID: "E", Ref: "sub"},
		wire.Command{Op: "account", ID: "I", Ref: "income"},
		wire.Command{Op: "center", ID: "c", Actor: "m"},
		wire.Command{Op: "grant", ID: "p", Ref: "p", Kind: "prepare", Day: 2},
		wire.Command{Op: "grant", ID: "r", Ref: "r", Kind: "approve", Day: 2},
		wire.Command{Op: "grant", ID: "a", Ref: "a", Kind: "audit", Day: 3},
		wire.Command{Op: "grant", ID: "m", Ref: "m", Kind: "approve", Day: 1},
		wire.Command{Op: "grant", ID: "self", Ref: "p", Kind: "audit", Day: 2},
	)
	h.submitted("j")
	return h
}

func TestLedgerReviewAndReversal(t *testing.T) {
	h := accountingFixture(t)
	h.run(wire.Command{Op: "close", Day: 1, Actor: "p"}, "pending")
	h.run(wire.Command{Op: "approve", ID: "j", Actor: "m"}, "forbidden")
	approve := wire.Command{Op: "approve", ID: "j", Actor: "r"}
	h.run(approve, "budget")
	h.ok(wire.Command{Op: "budget", ID: "c", Day: 1, Amount: 10, Actor: "m"}, approve)
	h.run(wire.Command{Op: "close", Day: 1, Actor: "p"}, "forbidden")
	h.run(wire.Command{Op: "budget", ID: "c", Day: 1, Amount: 9, Actor: "m"}, "exposure")
	reverse := wire.Command{Op: "reverse", ID: "v", Ref: "j", Actor: "p"}
	h.run(reverse, "open")
	h.ok(wire.Command{Op: "close", Day: 1, Actor: "a"}, reverse)
	h.run(wire.Command{Op: "reverse", ID: "other", Ref: "j", Actor: "no"}, "duplicate")
	h.ok(wire.Command{Op: "freeze", ID: "E"})
	approve.ID = "v"
	h.run(approve, "frozen")
	h.ok(wire.Command{Op: "restore", ID: "E"}, approve)
	for _, tc := range []struct {
		op, id, key, want string
		version           int
	}{
		{"detail", "V~v~1", "V~v~1", "v:I:10:active", 0},
		{"detail", "V~v~2", "V~v~2", "v:E:5:active", 0},
		{"trial", "expense", "expense", "expense:10:5:15:0", 1},
		{"historical", "expense", "expense", "expense:0:15:5", 1},
		{"historical", "E", "E", "expense:0:15:5:10", 0},
		{"income", "", "1", "10:10:0:a:1", 0},
		{"allowance", "c", "c", "2:m:0:-10:10", 0},
		{"chain", "j", "v", "reversal:2:r", 0},
		{"status", "v", "v", "c:2:p:posted:r", 1},
	} {
		rows := h.run(wire.Command{Op: tc.op, ID: tc.id, Day: 1, Version: tc.version}, "ok")
		if rows[tc.key] != tc.want {
			t.Fatal(tc, rows)
		}
	}
	h.ok(wire.Command{Op: "close", Day: 2, Actor: "a"}, wire.Command{Op: "close", Day: 3, Actor: "a"})
	h.run(wire.Command{Op: "close", Day: 4, Actor: "a"}, "forbidden")
}

func TestLedgerRecognition(t *testing.T) {
	h := accountingFixture(t)
	h.submitted("k")
	attach := wire.Command{Op: "attach", ID: "j", Kind: "payout", Ref: "P:bill"}
	calls := 0
	for _, tc := range []struct{ reply, row, want string }{
		{"offline", "", "deferred"}, {"lost", "", "deferred"}, {"missing", "", "missing"},
		{"ok", "refund:X:10:0:settled:X:Y:1:0", "mismatch"},
		{"ok", "payout:-:10:0:ready:X:Y:0:0", "waiting"},
		{"ok", "payout:-:15:0:settled:X:Y:1:0", "mismatch"},
		{"ok", "payout:-:10:0:reversed:X:Y:1:2", "ok"},
	} {
		calls = 0
		h.peer = func(service string, c wire.Command) wire.Result {
			calls++
			if service != "merchant" || c != (wire.Command{Op: "payment", ID: "P:bill"}) {
				t.Fatal(service, c)
			}
			return wire.Result{Code: tc.reply, Rows: map[string]string{c.ID: tc.row}}
		}
		h.run(attach, tc.want)
		if calls != 1 {
			t.Fatal(calls)
		}
	}
	if got := h.run(wire.Command{Op: "source", ID: "j"}, "ok"); got["j"] != "payout:P~bill:10" {
		t.Fatal(got)
	}
	h.peer = nil
	h.run(wire.Command{Op: "attach", ID: "k", Kind: "refund", Ref: "P:bill"}, "duplicate")
	h.ok(wire.Command{Op: "void", ID: "j", Actor: "p"})
	if got := h.run(wire.Command{Op: "source", ID: "j"}, "ok"); got["j"] != "-:-:0" {
		t.Fatal(got)
	}
	h.peer = func(service string, c wire.Command) wire.Result {
		if service != "plant" || c != (wire.Command{Op: "entry", ID: "job"}) {
			t.Fatal(service, c)
		}
		return wire.Result{Code: "ok", Rows: map[string]string{"job": "x:1:y:0:10:8:2"}}
	}
	h.ok(wire.Command{Op: "attach", ID: "k", Kind: "build", Ref: "job"})
}
