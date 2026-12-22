package subscription

import (
	"testing"

	"network/application"
)

func TestMarginalPricingAfterWithdrawal(t *testing.T) {
	r := New()
	check := func(got, want application.Status) {
		t.Helper()
		if got != want {
			t.Fatalf("got %s want %s", got, want)
		}
	}
	check(r.Plan("p", "x", 3, 101, 2, 1250), "ok")
	check(r.Seal("p"), "empty")
	check(r.Band("a", "p", 4, 5), "ok")
	check(r.Band("b", "p", 4, 7), "invalid")
	check(r.Band("b", "p", 7, 7), "ok")
	check(r.Seal("p"), "ok")
	check(r.Withdraw("p"), "ok")
	check(r.Band("c", "p", 8, 1), "conflict")
	for units, want := range map[int]Price{
		1: {101, 1, 0, 0, 12, 113},
		6: {101, 2, 4, 20, 15, 136},
		7: {101, 2, 5, 27, 16, 144},
		9: {101, 2, 7, 41, 17, 159},
	} {
		got, status := r.Price("p", units)
		check(status, "ok")
		if got != want {
			t.Errorf("price(%d) = %+v, want %+v", units, got, want)
		}
	}
	_, status := r.Price("p", 10)
	check(status, "ceiling")
}

func TestMaximumInvoiceAndFullCredit(t *testing.T) {
	r := New()
	r.Plan("p", "x", 2, 1_000_000, 0, 10_000)
	r.Band("a", "p", 10_000_000, 10_000)
	r.Seal("p")
	r.Contracts["s"] = &Contract{Status: "active", Owner: "a", Period: Period{Cycle: 1, Start: 1, End: 2, Plan: "p", Daily: make(map[int]int)}}
	for _, id := range "abcdefghij" {
		if status := r.Event(string(id), "s", 1, 1_000_000); status != "ok" {
			t.Fatal(status)
		}
	}
	if status := r.Adjust("k", "a", "b", 1); status != "ceiling" {
		t.Fatal(status)
	}
	const gross = 200_002_000_000
	r.Advance(3)
	if r.Bill("i", "s") != "ok" || r.Invoices["i"].Total != gross {
		t.Fatal(r.Invoices["i"])
	}
	if r.Deposit("d", "a", 200_000_000_001) != "invalid" || r.Deposit("d", "a", 200_000_000_000) != "ok" {
		t.Fatal("deposit boundary")
	}
	if r.Dispute("q", "i", "a", gross) != "ok" || r.Resolve("q", "b", gross) != "ok" || r.Export("i", nil) != "ok" {
		t.Fatal("fully credited invoice should settle without funding")
	}
	e, status := r.Earned("i", 2)
	if status != "ok" || e.Net() != -100_001_000_000 || e.Tax != 100_001_000_000 {
		t.Fatal(e, status)
	}
}
