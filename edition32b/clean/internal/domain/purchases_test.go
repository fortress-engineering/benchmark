package domain

import "testing"

func TestAllocationConservesAwardTax(t *testing.T) {
	p := Purchase{Units: 1_000_000, Price: 99_999, Tax: 49_999_500_000}
	slot := Appointment{Day: 1, Remaining: p.Units}
	for _, part := range []struct{ units, tax int }{
		{1, 49_999},
		{999_998, 49_999_400_001},
		{1, 50_000},
	} {
		c := Consignment{Units: part.units}
		if f := p.Schedule(&c, &slot, 1); f != "" || c.Tax != part.tax || c.Gross != part.units*p.Price+part.tax {
			t.Fatalf("part %+v: %+v, fault %s", part, c, f)
		}
	}
}

func TestRankingAndExpiry(t *testing.T) {
	a := Agreement{SKU: "x", Price: 1, Lot: 1, Rate: 5000, Expiry: 2, Status: "active"}
	s := Supplier{Status: "active", Limit: 5}
	tender := Tender{Units: 3, Deadline: 3}
	q := Quote{ID: "A", Price: 1, Arrival: 4}
	if f := tender.PriceBid(&q, "x", a, s, 2); f != "" || q.Gross != 5 || q.Tax != 2 {
		t.Fatalf("round once at expiry: %+v %s", q, f)
	}
	if f := tender.PriceBid(&q, "x", a, s, 3); f != "expired" {
		t.Fatal(f)
	}
	if !s.CanCommit(5, 0) || s.CanCommit(5, 1) || s.CanCommit(6, 0) {
		t.Fatal("wrong credit decision")
	}
	other := q
	other.ID = "a"
	if !q.PreferredTo(&other) {
		t.Fatal("ASCII tie break")
	}
	other.Arrival--
	if q.PreferredTo(&other) {
		t.Fatal("arrival must precede ID")
	}
	other.Gross++
	if !q.PreferredTo(&other) {
		t.Fatal("price must precede arrival")
	}
}
