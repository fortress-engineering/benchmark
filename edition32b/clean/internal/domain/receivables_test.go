package domain

import "testing"

func TestCumulativeSettlement(t *testing.T) {
	i := Receivable{Gross: 6, Base: 9, Status: "open"}
	b := Buyer{Exposure: 9}
	d := Deposit{Cashier: "cash", Unapplied: 20}
	rate := ExchangeRate{Amount: 25000}
	for n, want := range []int{2, 1, 2, 1, 2, 1} {
		a := Allocation{Foreign: 1, Actor: "clerk"}
		if f := i.Apply(&a, &d, &b, rate); f != "" || a.Principal != want || a.Cash != 3 {
			t.Fatalf("part %d: %+v %s", n, a, f)
		}
	}
	if i.Status != "paid" || i.PaidBase != 9 || b.Exposure != 0 || b.RealizedFX != 9 || d.Unapplied != 2 {
		t.Fatalf("%+v %+v %+v", i, b, d)
	}
}

func TestFullRangeSettlement(t *testing.T) {
	i := Receivable{Gross: 2_000_000_000, Base: 10_000_000_000, Status: "open"}
	b := Buyer{Exposure: i.Base}
	d := Deposit{Cashier: "cash", Unapplied: i.Base}
	rate := ExchangeRate{Amount: 50_000}
	for _, part := range []struct {
		units int
		fault Fault
	}{{1_000_000_001, Invalid}, {1_000_000_000, ""}, {1_000_000_000, ""}} {
		a := Allocation{Foreign: part.units, Actor: "clerk"}
		if f := i.Apply(&a, &d, &b, rate); f != part.fault {
			t.Fatal(f)
		}
	}
	if i.Status != "paid" || i.PaidBase != i.Base || b.Exposure != 0 || d.Unapplied != 0 {
		t.Fatalf("%+v %+v %+v", i, b, d)
	}
}

func TestTradeLimits(t *testing.T) {
	const max = 1_000_000_000_000
	b, f := NewBuyer("EUR", max, 90)
	if f != "" {
		t.Fatal(f)
	}
	b.Exposure = max - 1
	if b.SetLimit(max+1) != Invalid || b.SetLimit(max-2) != "exposure" || b.Limit != max {
		t.Fatal(b)
	}
	o := Offer{Status: "open", Expiry: 1, Units: 1, Discount: 1, Base: 2}
	d, p := Deal{Available: 1}, Promotion{Remaining: 1}
	c := Commitment{Buyer: b, Offer: &o, Deal: &d, Promo: &p}
	if c.Confirm(1, 0) != "credit" || d.Available != 1 || p.Remaining != 1 {
		t.Fatal(c)
	}
	o.Base = 1
	if c.Confirm(1, 0) != "" || b.Exposure != max || d.Available != 0 || p.Remaining != 0 {
		t.Fatal(c)
	}
}
