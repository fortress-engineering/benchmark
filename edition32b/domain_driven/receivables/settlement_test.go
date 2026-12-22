package receivables

import (
	"network/decision"
	"network/exchange"
	"testing"
)

func TestMaximumInvoiceCumulativeShare(t *testing.T) {
	l := New()
	m := exchange.New()
	if l.Enroll("B", "EUR", 1_000_000_000_001, 90) != decision.Invalid {
		t.Fatal("above limit")
	}
	if l.Enroll("B", "EUR", 1_000_000_000_000, 90) != decision.OK {
		t.Fatal("at limit")
	}
	if m.Publish("R", "EUR", 50000) != decision.OK {
		t.Fatal("rate")
	}
	if l.Buyers["B"].Commit(10_000_000_000) != decision.OK {
		t.Fatal("credit")
	}
	l.Issue("I", "S", "B", "issuer", 2_000_000_000, 10_000_000_000, 1)
	if l.Deposit("D", "B", "cashier", 10_000_000_000) != decision.OK {
		t.Fatal("deposit")
	}
	if l.Apply("A", "I", "D", "clerk", 1_000_000_001, m) != decision.Invalid {
		t.Fatal("application cap")
	}
	for _, id := range []string{"A", "B"} {
		if d := l.Apply(id, "I", "D", "clerk", 1_000_000_000, m); d != decision.OK {
			t.Fatal(id, d)
		}
		if l.Applications[id].Principal != 5_000_000_000 {
			t.Fatal(l.Applications[id])
		}
	}
	if l.Buyers["B"].Exposure != 0 || l.Receipts["D"].Unapplied != 0 {
		t.Fatal("residual balance")
	}
}
