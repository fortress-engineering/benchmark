package main

import (
	"bytes"
	"network/wire"
	"reflect"
	"testing"
)

type ledgerCmd = wire.Command
type ledgerFixture struct {
	t     *testing.T
	state []byte
	peer  wire.Call
}

func (f *ledgerFixture) run(c ledgerCmd, want string) map[string]string {
	f.t.Helper()
	next, r := ledger(f.state, c, f.peer)
	if r.Code != want || (want != "ok" || r.Rows != nil) && !bytes.Equal(next, f.state) || want != "ok" && r.Rows != nil {
		f.t.Fatalf("%+v got %+v want %s", c, r, want)
	}
	f.state = next
	return r.Rows
}
func (f *ledgerFixture) ok(cmds ...ledgerCmd) {
	f.t.Helper()
	for _, c := range cmds {
		if f.run(c, "ok") != nil {
			f.t.Fatal(c)
		}
	}
}
func (f *ledgerFixture) read(c ledgerCmd, want map[string]string) {
	f.t.Helper()
	if got := f.run(c, "ok"); !reflect.DeepEqual(got, want) {
		f.t.Fatalf("%+v got %v want %v", c, got, want)
	}
}

func newLedgerFixture(t *testing.T) *ledgerFixture {
	f := &ledgerFixture{t: t}
	f.ok(ledgerCmd{Op: "group", ID: "Costs", Kind: "expense"},
		ledgerCmd{Op: "group", ID: "Sub", Kind: "expense", Ref: "Costs"},
		ledgerCmd{Op: "account", ID: "A", Ref: "Sub"}, ledgerCmd{Op: "account", ID: "B", Ref: "Costs"},
		ledgerCmd{Op: "group", ID: "Sales", Kind: "income"}, ledgerCmd{Op: "account", ID: "I", Ref: "Sales"},
		ledgerCmd{Op: "center", ID: "C", Actor: "M"},
		ledgerCmd{Op: "grant", ID: "Prep", Kind: "prepare", Ref: "P", Day: 3},
		ledgerCmd{Op: "grant", ID: "Review", Kind: "approve", Ref: "R", Day: 3},
		ledgerCmd{Op: "grant", ID: "Audit", Kind: "audit", Ref: "U", Day: 3},
		ledgerCmd{Op: "journal", ID: "J", Actor: "P", Ref: "C", Day: 1})
	return f
}
func (f *ledgerFixture) submit(id string) {
	f.ok(ledgerCmd{Op: "line", ID: id + "Z", Ref: id, Key: "A", Amount: 7},
		ledgerCmd{Op: "line", ID: id + "B", Ref: id, Key: "A", Amount: -2},
		ledgerCmd{Op: "line", ID: id + "A", Ref: id, Key: "I", Amount: -5},
		ledgerCmd{Op: "submit", ID: id, Actor: "P"})
}

func TestLedgerSplit(t *testing.T) {
	f := newLedgerFixture(t)
	f.ok(ledgerCmd{Op: "weights", ID: "W", Ref: "T", Key: "B", Units: 1}, ledgerCmd{Op: "weights", ID: "X", Ref: "T", Key: "A", Units: 1})
	d := ledgerCmd{Op: "distribute", ID: "D", Ref: "J", Key: "T", Amount: -1}
	f.run(d, "dust")
	d.Amount = -5
	f.ok(d, ledgerCmd{Op: "redact", ID: "D~D~A"}, ledgerCmd{Op: "weights", ID: "Y", Ref: "T", Key: "I", Units: 3})
	f.read(ledgerCmd{Op: "split", ID: "D"}, map[string]string{"A": "-3", "B": "-2"})
	f.read(ledgerCmd{Op: "preview", ID: "J"}, map[string]string{"B": "-2"})
	f.read(ledgerCmd{Op: "detail", ID: "D~D~A"}, map[string]string{"D~D~A": "J:A:-3:removed"})
}

func TestLedgerCloseAndReverse(t *testing.T) {
	f := newLedgerFixture(t)
	f.submit("J")
	approve := ledgerCmd{Op: "approve", ID: "J", Actor: "R"}
	f.ok(ledgerCmd{Op: "freeze", ID: "A"})
	f.run(approve, "frozen")
	f.ok(ledgerCmd{Op: "restore", ID: "A"})
	f.run(approve, "budget")
	f.ok(ledgerCmd{Op: "budget", ID: "C", Day: 1, Actor: "M", Amount: 5}, approve,
		ledgerCmd{Op: "grant", ID: "Self", Ref: "R", Day: 1, Kind: "audit"})
	f.run(ledgerCmd{Op: "close", Day: 1, Actor: "R"}, "forbidden")
	f.ok(ledgerCmd{Op: "close", Day: 1, Actor: "U"}, ledgerCmd{Op: "close", Day: 2, Actor: "U"},
		ledgerCmd{Op: "reverse", ID: "V", Ref: "J", Actor: "P"})
	f.run(ledgerCmd{Op: "reverse", ID: "Other", Ref: "J", Actor: "R"}, "duplicate")
	f.read(ledgerCmd{Op: "detail", ID: "V~V~1"}, map[string]string{"V~V~1": "V:I:5:active"})
	f.ok(ledgerCmd{Op: "approve", ID: "V", Actor: "R"})
	f.read(ledgerCmd{Op: "trial", ID: "Costs"}, map[string]string{"Costs": "expense:5:2:7:0"})
	f.read(ledgerCmd{Op: "historical", ID: "Costs", Day: 1, Version: 1}, map[string]string{"Costs": "expense:0:7:2"})
	f.read(ledgerCmd{Op: "historical", ID: "Costs", Day: 2}, map[string]string{"Costs": "expense:5:0:0:5"})
	f.read(ledgerCmd{Op: "income", Day: 1}, map[string]string{"1": "5:5:0:U:1"})
	f.read(ledgerCmd{Op: "allowance", ID: "C"}, map[string]string{"C": "3:M:0:-5:5"})
	f.read(ledgerCmd{Op: "chain", ID: "J"}, map[string]string{"V": "reversal:3:R"})
}

func TestLedgerRecognition(t *testing.T) {
	for _, tc := range []struct{ kind, service, op, ref, value string }{
		{"build", "plant", "entry", "Job", "J:1:H:5:0:3:2"},
		{"sale", "sales", "receivable", "Bill", "S:B:9:5:1:8:4:3:open"},
		{"service", "service", "invoice", "Repair", "5:4:1:0:3:1"},
		{"payout", "merchant", "payment", "P:Bill", "payout:-:5:0:reversed:O:A:1:2"},
		{"refund", "merchant", "payment", "Return", "refund:T:5:1:settled:O:A:1:0"},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			f := newLedgerFixture(t)
			f.submit("J")
			calls := 0
			f.peer = func(service string, c ledgerCmd) wire.Result {
				calls++
				if service != tc.service || c != (ledgerCmd{Op: tc.op, ID: tc.ref}) {
					t.Fatal(service, c)
				}
				if calls == 1 {
					return answer("lost")
				}
				return row(tc.ref, "%s", tc.value)
			}
			attach := ledgerCmd{Op: "attach", ID: "J", Ref: tc.ref, Kind: tc.kind}
			f.run(attach, "deferred")
			f.ok(attach)
			if tc.kind == "payout" {
				f.read(ledgerCmd{Op: "source", ID: "J"}, map[string]string{"J": "payout:P~Bill:5"})
				f.ok(ledgerCmd{Op: "journal", ID: "K", Actor: "P", Ref: "C", Day: 1})
				f.submit("K")
				attach.Kind, attach.ID = "refund", "K"
				f.run(attach, "duplicate")
			}
			if calls != 2 {
				t.Fatal(calls)
			}
		})
	}
}

func TestLedgerAuthorityAndCorrection(t *testing.T) {
	f := newLedgerFixture(t)
	f.submit("J")
	f.ok(ledgerCmd{Op: "revoke", ID: "Review"},
		ledgerCmd{Op: "grant", ID: "Manager", Kind: "approve", Ref: "M", Day: 1},
		ledgerCmd{Op: "grant", ID: "Own", Kind: "approve", Ref: "P", Day: 1},
		ledgerCmd{Op: "budget", ID: "C", Day: 1, Amount: 5, Actor: "M"})
	for _, actor := range []string{"R", "M", "P"} {
		f.run(ledgerCmd{Op: "approve", ID: "J", Actor: actor}, "forbidden")
	}
	f.ok(ledgerCmd{Op: "grant", ID: "Replacement", Kind: "approve", Ref: "R", Day: 1},
		ledgerCmd{Op: "approve", ID: "J", Actor: "R"},
		ledgerCmd{Op: "close", Day: 1, Actor: "U"},
		ledgerCmd{Op: "grant", ID: "Former", Kind: "prepare", Ref: "R", Day: 2})
	f.run(ledgerCmd{Op: "correction", ID: "K", Ref: "J", Actor: "R"}, "forbidden")
	f.ok(ledgerCmd{Op: "correction", ID: "K", Ref: "J", Actor: "P"})
	f.read(ledgerCmd{Op: "preview", ID: "K"}, map[string]string{})
	f.run(ledgerCmd{Op: "close", Day: 2, Actor: "U"}, "pending")
	f.submit("K")
	f.run(ledgerCmd{Op: "approve", ID: "K", Actor: "R"}, "forbidden")
	f.ok(ledgerCmd{Op: "revoke", ID: "Replacement"}, ledgerCmd{Op: "void", ID: "K", Actor: "P"})
	f.read(ledgerCmd{Op: "status", ID: "J", Version: 1}, map[string]string{"J": "C:1:P:posted:R"})
}
