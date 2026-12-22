package main

import (
	"bytes"
	"testing"

	"network/wire"
)

type ledgerTest struct {
	t     *testing.T
	state []byte
	peer  wire.Call
}

func (l *ledgerTest) run(c wire.Command, want string) map[string]string {
	l.t.Helper()
	before := bytes.Clone(l.state)
	next, r := runLedger(l.state, c, l.peer)
	if r.Code != want || (r.Code != "ok" || r.Rows != nil) && !bytes.Equal(before, next) {
		l.t.Fatalf("%+v got %+v, expected %s and stable reads/errors", c, r, want)
	}
	l.state = next
	return r.Rows
}

func (l *ledgerTest) check(c wire.Command, key, want string) {
	l.t.Helper()
	rows := l.run(c, "ok")
	if rows[key] != want {
		l.t.Fatalf("%+v got %v, want %q", c, rows, want)
	}
}

func submittedLedger(t *testing.T) *ledgerTest {
	l := &ledgerTest{t: t}
	for _, c := range []wire.Command{
		{Op: "group", ID: "exp", Kind: "expense"},
		{Op: "group", ID: "sub", Kind: "expense", Ref: "exp"},
		{Op: "group", ID: "inc", Kind: "income"},
		{Op: "account", ID: "a", Ref: "sub"},
		{Op: "account", ID: "b", Ref: "inc"},
		{Op: "center", ID: "c", Actor: "m"},
		{Op: "grant", ID: "p", Ref: "p", Kind: "prepare", Day: 3},
		{Op: "grant", ID: "r", Ref: "r", Kind: "approve", Day: 3},
		{Op: "grant", ID: "m", Ref: "m", Kind: "approve", Day: 3},
		{Op: "grant", ID: "x", Ref: "x", Kind: "audit", Day: 3},
		{Op: "grant", ID: "y", Ref: "r", Kind: "audit", Day: 1},
		{Op: "journal", ID: "j", Ref: "c", Actor: "p", Day: 1},
		{Op: "line", ID: "z", Ref: "j", Key: "a", Amount: 13},
		{Op: "line", ID: "b", Ref: "j", Key: "a", Amount: -3},
		{Op: "line", ID: "a", Ref: "j", Key: "b", Amount: -10},
		{Op: "line", ID: "0", Ref: "j", Key: "b", Amount: -1},
		{Op: "redact", ID: "0"},
		{Op: "submit", ID: "j", Actor: "p"},
	} {
		l.run(c, "ok")
	}
	return l
}

func TestLedgerApprovalsReversalAndTrial(t *testing.T) {
	l := submittedLedger(t)
	l.run(wire.Command{Op: "close", Day: 1, Actor: "x"}, "pending")
	l.run(wire.Command{Op: "approve", ID: "j", Actor: "m"}, "forbidden")
	review := wire.Command{Op: "approve", ID: "j", Actor: "r"}
	l.run(wire.Command{Op: "freeze", ID: "a"}, "ok")
	l.run(review, "frozen")
	l.run(wire.Command{Op: "restore", ID: "a"}, "ok")
	l.run(review, "budget")
	l.run(wire.Command{Op: "budget", ID: "c", Actor: "m", Day: 1, Amount: 10}, "ok")
	l.run(wire.Command{Op: "revoke", ID: "r"}, "ok")
	l.run(review, "forbidden")
	l.run(wire.Command{Op: "grant", ID: "new", Ref: "r", Kind: "approve", Day: 2}, "ok")
	l.run(review, "ok")
	l.run(wire.Command{Op: "close", Day: 1, Actor: "r"}, "forbidden")
	reverse := wire.Command{Op: "reverse", ID: "v", Ref: "j", Actor: "p"}
	l.run(reverse, "open")
	l.run(wire.Command{Op: "close", Day: 1, Actor: "x"}, "ok")
	l.check(wire.Command{Op: "income", Day: 1}, "1", "10:10:0:x:1")
	l.check(wire.Command{Op: "trial", ID: "exp"}, "exp", "expense:10:0:0:10")
	l.run(reverse, "ok")
	l.run(wire.Command{Op: "reverse", ID: "again", Ref: "j", Actor: "x"}, "duplicate")
	l.check(wire.Command{Op: "detail", ID: "V~v~1"}, "V~v~1", "v:b:10:active")
	l.check(wire.Command{Op: "detail", ID: "V~v~2"}, "V~v~2", "v:a:3:active")
	l.run(wire.Command{Op: "approve", ID: "v", Actor: "r"}, "ok")
	l.check(wire.Command{Op: "allowance", ID: "c"}, "c", "2:m:0:-10:10")
	l.check(wire.Command{Op: "chain", ID: "j"}, "v", "reversal:2:r")
	l.check(wire.Command{Op: "status", ID: "v", Version: 1}, "v", "c:2:p:posted:r")
	l.run(wire.Command{Op: "close", Day: 2, Actor: "r"}, "forbidden")
	l.run(wire.Command{Op: "close", Day: 2, Actor: "x"}, "ok")
	l.check(wire.Command{Op: "historical", Day: 1, ID: "exp", Version: 1}, "exp", "expense:0:13:3")
	l.check(wire.Command{Op: "historical", Day: 2, ID: "exp"}, "exp", "expense:10:3:13:0")
	l.run(wire.Command{Op: "account", ID: "late", Ref: "exp"}, "ok")
	l.run(wire.Command{Op: "historical", Day: 2, ID: "late"}, "missing")
}

func TestLedgerRecognition(t *testing.T) {
	original := submittedLedger(t)
	for _, tc := range []struct{ kind, ref, service, op, value, code, source string }{
		{"build", "f", "plant", "entry", "job:1:a:6:4:3:7", "ok", "build:f:10"},
		{"service", "f", "service", "invoice", "10:4:1:5:0:0", "ok", "service:f:10"},
		{"sale", "f", "sales", "receivable", "s:b:9:10:5:0:0:0:open", "ok", "sale:f:10"},
		{"payout", "P:f", "merchant", "payment", "payout:-:10:0:reversed:a:b:1:2", "ok", "payout:P~f:10"},
		{"refund", "f", "merchant", "payment", "refund:r:10:2:settled:a:b:1:0", "ok", "refund:f:10"},
		{"refund", "f", "merchant", "payment", "refund:r:10:2:ready:a:b:0:0", "waiting", "-:-:0"},
		{"payout", "f", "merchant", "payment", "refund:r:10:2:ready:a:b:0:0", "mismatch", "-:-:0"},
		{"service", "f", "service", "invoice", "13:4:1:8:0:0", "mismatch", "-:-:0"},
	} {
		l := *original
		cmd := wire.Command{Op: "attach", ID: "j", Kind: tc.kind, Ref: tc.ref}
		for _, mode := range []string{"offline", "lost", "missing", "ok"} {
			calls := 0
			l.peer = func(service string, c wire.Command) wire.Result {
				calls++
				if service != tc.service || c != (wire.Command{Op: tc.op, ID: tc.ref}) {
					t.Fatal(service, c)
				}
				return wire.Result{Code: mode, Rows: map[string]string{tc.ref: tc.value}}
			}
			want := map[string]string{"lost": "deferred", "offline": "deferred", "missing": "missing", "ok": tc.code}[mode]
			l.run(cmd, want)
			if calls != 1 {
				t.Fatal("peer calls", calls)
			}
		}
		l.check(wire.Command{Op: "source", ID: "j"}, "j", tc.source)
		l.run(wire.Command{Op: "void", ID: "j", Actor: "p"}, "ok")
		l.check(wire.Command{Op: "source", ID: "j"}, "j", "-:-:0")
	}
}
