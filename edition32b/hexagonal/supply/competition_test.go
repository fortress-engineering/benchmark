package supply

import (
	"testing"

	"network/application"
)

type emptyShelf struct{}

func (emptyShelf) Observe(site, sku string) (Stock, application.Status) {
	return Stock{Space: 100}, application.OK
}

func requireOK(t *testing.T, results ...application.Status) {
	t.Helper()
	for i, status := range results {
		if status != application.OK {
			t.Fatalf("step %d: %s", i+1, status)
		}
	}
}

func biddingOffice(t *testing.T, expiry int) *Office {
	t.Helper()
	o := New()
	requireOK(t,
		o.Supplier("v", 5, 3, "domestic"),
		o.Terms("a", Agreement{Supplier: "v", SKU: "x", Price: 1, Lot: 1, Rate: 5000, Expiry: expiry}),
		o.Plan("plan", "s", "x", 0, 6),
		o.Survey("plan", emptyShelf{}),
		o.Solicit("t", "plan", 3, 2, "buyer"),
		o.Solicit("u", "plan", 3, 2, "buyer"),
		o.Bid("q", "t", "a", 1, 4),
		o.Bid("r", "u", "a", 1, 4),
	)
	return o
}

func TestExpiryRecheckedAtAward(t *testing.T) {
	o := biddingOffice(t, 2)
	requireOK(t, o.Advance(2))
	if q, s := o.Rank("t"); s != "ok" || q.Gross != 5 {
		t.Fatal(q, s)
	}
	requireOK(t, o.Advance(3))
	if _, s := o.Rank("t"); s != "empty" {
		t.Fatal(s)
	}
	if s := o.Award("p", "t", "manager"); s != "empty" || o.Agreements["a"].Status != "active" {
		t.Fatal(s)
	}
}

func TestExposureAndTermination(t *testing.T) {
	o := biddingOffice(t, 4)
	requireOK(t, o.Advance(3), o.Award("p", "t", "manager"))
	if s := o.Revise("v", 4, 1); s != "exposure" {
		t.Fatal(s)
	}
	if s := o.Award("p2", "u", "manager"); s != "empty" {
		t.Fatal(s)
	}
	requireOK(t, o.Terminate("p", "manager"), o.Award("p2", "u", "manager"))
	if o.Vendors["v"].Exposure != 5 {
		t.Fatal(o.Vendors["v"])
	}
}

func TestCumulativeTaxAllocation(t *testing.T) {
	p := Purchase{Units: 3, Price: 1, Amounts: priceLot(1, 3, 5000)}
	if p.Gross != 5 || p.Tax != 2 {
		t.Fatal(p)
	}
	for _, tax := range []int{0, 1, 1} {
		if got := p.allocation(1); got.Tax != tax || got.Gross != 1+tax {
			t.Fatal(got)
		}
		p.Planned++
	}
	p = Purchase{Units: 1000000, Price: 100000, Amounts: priceLot(100000, 1000000, 4999), Planned: 999999}
	if got := p.allocation(1); got.Tax != 49990 || got.Gross != 149990 {
		t.Fatal(got)
	}
}
