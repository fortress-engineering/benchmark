package sales

import (
	"network/application"
	"testing"
)

func TestLargestInvoice(t *testing.T) {
	o := New()
	check := func(got, want application.Status) {
		t.Helper()
		if got != want {
			t.Fatalf("got %q want %q", got, want)
		}
	}
	check(o.Customer("b", "EUR", 1_000_000_000_001, 90), "invalid")
	check(o.Customer("b", "EUR", 1_000_000_000_000, 90), "ok")
	check(o.Rate("r", "EUR", 50001), "invalid")
	check(o.Rate("r", "EUR", 50000), "ok")
	tariff := Tariff{SKU: "x", Currency: "EUR", Price: 100001, Minimum: 10000, Expiry: 1}
	check(o.Tariff("t", tariff), "invalid")
	tariff.Price = 100000
	check(o.Tariff("t", tariff), "ok")
	q := Request{Buyer: "b", SKU: "x", Site: "s", Units: 10001, Expiry: 1, TaxRate: 10000}
	check(o.Quote("q", q), "invalid")
	q.Units = 10000
	check(o.Quote("q", q), "ok")
	check(o.Limit("b", 9_999_999_999), "ok")
	check(o.Confirm("s", "q", "seller"), "credit")
	check(o.Limit("b", 10_000_000_000), "ok")
	check(o.Confirm("s", "q", "seller"), "ok")
	check(o.Limit("b", 9_999_999_999), "exposure")
	o.Sales["s"].Status = "exported"
	check(o.Bill("i", "s", "issuer"), "ok")
	check(o.Deposit("d", "b", 10_000_000_000, "cashier"), "ok")
	check(o.Apply("a", "i", "d", 1_000_000_001, "clerk"), "invalid")
	check(o.Apply("a", "i", "d", 1_000_000_000, "clerk"), "ok")
	check(o.Apply("b", "i", "d", 1_000_000_000, "clerk"), "ok")
	if i := o.Invoices["i"]; i.PaidBase != 10_000_000_000 || i.Status != "paid" || o.Buyers["b"].Exposure != 0 {
		t.Fatal(i)
	}
}

func TestCumulativePrincipalAndRealizedFX(t *testing.T) {
	o := New()
	o.Customer("b", "EUR", 100, 2)
	o.Buyers["b"].Exposure = 5
	o.Invoices["i"] = &Invoice{Buyer: "b", Gross: 4, Base: 5, Due: 3, Status: "open"}
	o.Rate("r", "EUR", 15000)
	o.Deposit("d", "b", 6, "cashier")
	o.Advance(34)
	o.Statement("before", "b")
	for n, want := range []int{3, 2, 1} {
		id := []string{"a", "b", "c"}[n]
		foreign := []int{2, 1, 1}[n]
		if n == 2 {
			o.Rate("r2", "EUR", 5000)
		}
		if status := o.Apply(id, "i", "d", foreign, "clerk"); status != "ok" {
			t.Fatal(status)
		}
		if a := o.Applications[id]; a.Cash != want {
			t.Fatal(a)
		}
	}
	if o.Applications["a"].Principal != 3 || o.Applications["b"].Principal != 1 || o.Applications["c"].Principal != 1 {
		t.Fatal("wrong cumulative allocation")
	}
	if i := o.Invoices["i"]; i.CashBase != 6 || i.PaidBase != 5 || o.Buyers["b"].RealizedFX != 1 {
		t.Fatal(i)
	}
	if s := o.Statements["before"]; s.Exposure != 5 || s.PastDue != 5 || s.Unapplied != 6 || s.RealizedFX != 0 {
		t.Fatal(s)
	}
}
