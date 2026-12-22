package merchant

import (
	"network/application"
	"testing"
)

type lostBank struct{ sent Instruction }

func (b *lostBank) Send(i Instruction) application.Status {
	b.sent = i
	return "deferred"
}
func (b *lostBank) Reconcile(i Instruction) application.Status {
	if b.sent != i {
		return "disputed"
	}
	return "ok"
}

func TestEarlyEvidence(t *testing.T) {
	m := New()
	bank := new(lostBank)
	check := func(got, want application.Status) {
		t.Helper()
		if got != want {
			t.Fatalf("got %s, want %s", got, want)
		}
	}
	check(m.Fund("d", 100), "ok")
	check(m.Payout("p", 60, "u"), "ok")
	check(m.Authorize("p", "v"), "ok")
	check(m.Send("p", bank), "deferred")
	if m.Reserved != 60 || m.Cash != 100 {
		t.Fatal(m.Balance)
	}
	check(m.Upload("l", "p", 61, "u"), "ok")
	check(m.Correct("l", 60, "x"), "waiting")
	check(m.Reconcile("p", bank), "ok")
	check(m.Close(1), "disputed")
	check(m.Match("l", "x"), "disputed")
	check(m.Correct("l", 60, "x"), "ok")
	check(m.Close(1), "ok")
	check(m.Amend("a", "p", 1, -60, "x"), "ok")
	check(m.Amend("b", "p", 1, -1, "x"), "invalid")
	check(m.Reverse("p", "x"), "ok")
	check(m.Close(2), "ok")
	if m.Books[1] != (Statement{Cash: 40, PostedGross: 60}) || m.Books[2] != (Statement{Cash: 100, Delta: -60}) {
		t.Fatal(m.Books)
	}
}

func TestIndependentShares(t *testing.T) {
	m := New()
	m.Import("o", "sku", 3, 4, 2)
	req := Request{Ref: "o", Site: "s", Requester: "q", Units: 1}
	if m.Allocate("r", req) != "dust" {
		t.Fatal("dust consumed")
	}
	req.Units = 2
	if m.Allocate("r", req) != "ok" || m.Allocate("r", req) != "ok" {
		t.Fatal("retry failed")
	}
	req.Units = 1
	if m.Allocate("s", req) != "ok" || m.Returns["s"].Gross != 2 || m.Returns["s"].Tax != 1 {
		t.Fatal("incorrect remainder")
	}
}
