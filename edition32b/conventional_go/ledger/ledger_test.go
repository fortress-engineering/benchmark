package ledger

import (
	"bytes"
	"maps"
	"testing"

	"network/wire"
)

type command = wire.Command
type fixture struct {
	t        *testing.T
	previous []byte
	call     wire.Call
}

func (f *fixture) run(c command, want string) map[string]string {
	f.t.Helper()
	next, r := Handle(f.previous, c, f.call)
	if r.Code != want {
		f.t.Fatalf("%+v got %v, want %s", c, r, want)
	}
	if (want != "ok" || r.Rows != nil) && !bytes.Equal(next, f.previous) {
		f.t.Fatalf("%+v mutated snapshot", c)
	}
	f.previous = next
	return r.Rows
}

func (f *fixture) ok(commands ...command) {
	f.t.Helper()
	for _, c := range commands {
		f.run(c, "ok")
	}
}

func (f *fixture) rows(c command, want map[string]string) {
	f.t.Helper()
	got := f.run(c, "ok")
	if got == nil || !maps.Equal(got, want) {
		f.t.Fatalf("%+v got %v, want %v", c, got, want)
	}
}

func setup(t *testing.T) *fixture {
	f := &fixture{t: t}
	f.ok(
		command{Op: "group", ID: "E", Kind: "expense"},
		command{Op: "group", ID: "Child", Kind: "expense", Ref: "E"},
		command{Op: "account", ID: "A", Ref: "Child"},
		command{Op: "account", ID: "B", Ref: "E"},
		command{Op: "group", ID: "I", Kind: "income"},
		command{Op: "account", ID: "C", Ref: "I"},
		command{Op: "center", ID: "unit", Actor: "mgr"},
		command{Op: "grant", ID: "p", Ref: "prep", Kind: "prepare", Day: 3},
		command{Op: "grant", ID: "a", Ref: "review", Kind: "approve", Day: 3},
		command{Op: "grant", ID: "u", Ref: "audit", Kind: "audit", Day: 3},
		command{Op: "journal", ID: "j", Ref: "unit", Actor: "prep", Day: 1},
	)
	return f
}

func (f *fixture) enter(id string) {
	f.ok(
		command{Op: "line", ID: id + "3", Ref: id, Key: "A", Amount: 15},
		command{Op: "line", ID: id + "1", Ref: id, Key: "A", Amount: -5},
		command{Op: "line", ID: id + "2", Ref: id, Key: "C", Amount: -10},
		command{Op: "submit", ID: id, Actor: "prep"},
	)
}

func TestAllocation(t *testing.T) {
	f := setup(t)
	f.ok(command{Op: "weights", ID: "1", Ref: "w", Key: "B", Units: 10000}, command{Op: "weights", ID: "2", Ref: "w", Key: "A", Units: 10000})
	c := command{Op: "distribute", ID: "d", Ref: "j", Key: "w", Amount: 1}
	f.run(c, "dust")
	c.Amount = -999999999999
	f.ok(c, command{Op: "redact", ID: "D~d~B"}, command{Op: "weights", ID: "3", Ref: "w", Key: "C", Units: 1})
	f.rows(command{Op: "split", ID: "d"}, map[string]string{"A": "-500000000000", "B": "-499999999999"})
	f.rows(command{Op: "preview", ID: "j"}, map[string]string{"A": "-500000000000"})
}

func TestPostingAndReversal(t *testing.T) {
	f := setup(t)
	f.enter("j")
	approve := command{Op: "approve", ID: "j", Actor: "review"}
	f.ok(command{Op: "freeze", ID: "A"})
	f.run(approve, "frozen")
	f.ok(command{Op: "restore", ID: "A"})
	f.run(approve, "budget")
	f.ok(command{Op: "budget", ID: "unit", Actor: "mgr", Day: 1, Amount: 10}, approve)
	f.rows(command{Op: "trial", ID: "E"}, map[string]string{"E": "expense:0:15:5:10"})
	reverse := command{Op: "reverse", ID: "r", Ref: "j", Actor: "prep"}
	f.run(reverse, "open")
	f.ok(command{Op: "close", Day: 1, Actor: "audit"}, reverse)
	f.rows(command{Op: "income", Day: 1}, map[string]string{"1": "10:10:0:audit:1"})
	f.rows(command{Op: "detail", ID: "V~r~1"}, map[string]string{"V~r~1": "r:A:5:active"})
	f.run(command{Op: "reverse", ID: "q", Ref: "j", Actor: "unauthorized"}, "duplicate")
	f.ok(command{Op: "approve", ID: "r", Actor: "review"})
	f.rows(command{Op: "chain", ID: "j"}, map[string]string{"r": "reversal:2:review"})
	f.rows(command{Op: "allowance", ID: "unit"}, map[string]string{"unit": "2:mgr:0:-10:10"})
	f.rows(command{Op: "trial", ID: "E"}, map[string]string{"E": "expense:10:5:15:0"})
	f.rows(command{Op: "historical", ID: "E", Day: 1, Version: 1}, map[string]string{"E": "expense:0:15:5"})
}

func TestMandates(t *testing.T) {
	f := setup(t)
	f.ok(command{Op: "revoke", ID: "p"})
	f.run(command{Op: "submit", ID: "j", Actor: "prep"}, "forbidden")
	f.run(command{Op: "close", Day: 1, Actor: "audit"}, "pending")
	f.ok(command{Op: "void", ID: "j", Actor: "prep"}, command{Op: "grant", ID: "temporary", Ref: "prep", Kind: "prepare", Day: 1}, command{Op: "close", Day: 1, Actor: "audit"})
	f.run(command{Op: "journal", ID: "k", Ref: "unit", Actor: "prep", Day: 2}, "forbidden")
	f.ok(command{Op: "revoke", ID: "temporary"})
}

func TestRecognition(t *testing.T) {
	for _, tc := range []struct{ kind, service, op, ref, projection, source string }{
		{"build", "plant", "entry", "e", "job:1:a:10:0:3:7", "build:e:10"},
		{"sale", "sales", "receivable", "e", "s:b:11:10:5:0:0:0:open", "sale:e:10"},
		{"service", "service", "invoice", "e", "10:4:1:5:0:0", "service:e:10"},
		{"refund", "merchant", "payment", "e", "refund:r:10:1:settled:o:a:1:0", "refund:e:10"},
		{"payout", "merchant", "payment", "P:b", "payout:-:10:0:reversed:o:a:1:2", "payout:P~b:10"},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			f := setup(t)
			f.enter("j")
			c := command{Op: "attach", ID: "j", Ref: tc.ref, Kind: tc.kind}
			f.call = func(string, command) wire.Result { return result("lost") }
			f.run(c, "deferred")
			f.call = func(service string, request command) wire.Result {
				if service != tc.service || request != (command{Op: tc.op, ID: tc.ref}) {
					t.Fatalf("wrong peer %s %+v", service, request)
				}
				return wire.Result{Code: "ok", Rows: map[string]string{tc.ref: tc.projection}}
			}
			f.ok(c)
			f.rows(command{Op: "source", ID: "j"}, map[string]string{"j": tc.source})
			f.ok(command{Op: "journal", ID: "k", Ref: "unit", Actor: "prep", Day: 1})
			f.enter("k")
			c.ID = "k"
			if tc.kind == "payout" {
				c.Kind = "refund"
			}
			f.call = nil
			f.run(c, "duplicate")
		})
	}
}
