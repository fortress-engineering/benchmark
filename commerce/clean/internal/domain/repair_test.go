package domain

import (
	"strconv"
	"testing"
)

func TestRepairLineLimits(t *testing.T) {
	ticket := Ticket{Status: "estimated", Labor: 1_000_000, Covered: true}
	parts := make(map[string]*Component)
	for _, p := range []*Component{{Units: 10001, Price: 1}, {Units: 1, Price: 100001}} {
		if ticket.Quote("bad", p) != Invalid {
			t.Fatal("oversized line")
		}
	}
	for i := 0; i < 20; i++ {
		id := strconv.Itoa(i)
		parts[id] = &Component{Units: 10000, Price: 100000}
		if f := ticket.Quote(id, parts[id]); f != "" {
			t.Fatal(f)
		}
	}
	e, f := ticket.Estimate(parts, 500, 5)
	if f != "" || e.Total != 20_001_000_000 || e.Due() != 20_000_999_500 {
		t.Fatal(e, f)
	}
	if f := parts["0"].Withdraw(ticket); f != "" {
		t.Fatal(f)
	}
	if f := ticket.Quote("extra", &Component{Units: 1, Price: 1}); f != "limit" {
		t.Fatal(f)
	}
	e, _ = ticket.Estimate(parts, 500, 5)
	if e.Total != 19_001_000_000 {
		t.Fatal(e)
	}
}

func TestRepairCoverage(t *testing.T) {
	p := Policy{Limit: 500, MaxClaims: 1, Term: 1, Deductible: 30}
	d := p.Activate("order", "policy", "owner", 1)
	ticket := d.Open("first", "device", "shop", "", 2, p)
	if !ticket.Covered {
		t.Fatal("inclusive expiry")
	}
	if f := ticket.Diagnose("wear", "tech", 400); f != "" {
		t.Fatal(f)
	}
	e, _ := ticket.Estimate(nil, d.Remaining, p.Deductible)
	if e.Benefit != 370 || ticket.Consent("owner", 30, e) != "" {
		t.Fatal(e)
	}
	d.RecordRepair(*ticket, nil)
	again, _ := ticket.Estimate(nil, d.Remaining, p.Deductible)
	if again.Benefit != 370 || d.Remaining != 130 || d.Claims != 1 {
		t.Fatal(again, d)
	}
	if d.Open("next", "device", "shop", "", 2, p).Covered {
		t.Fatal("exhausted claims")
	}
	recall := d.Open("recall", "device", "shop", "r", 3, p)
	if f := recall.Diagnose("damage", "tech", 850); f != "" {
		t.Fatal(f)
	}
	e, _ = recall.Estimate(nil, d.Remaining, p.Deductible)
	if e.Benefit != 850 || recall.Consent("owner", 0, e) != "" {
		t.Fatal(e)
	}
	b := &Bulletin{Status: "lifted"}
	d.RecordRepair(*recall, b)
	if b.AppliedCount != 1 || !d.Applied["r"] || d.Remaining != 130 || d.Claims != 1 {
		t.Fatal(b, d)
	}
}
