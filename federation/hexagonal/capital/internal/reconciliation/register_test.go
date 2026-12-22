package reconciliation

import "testing"

type payrollStub struct {
	Sources
	posting Posting
}

func (p payrollStub) Payroll(string) (Posting, string) { return p.posting, "" }

func TestOffsettingAmountsStillRequireInvestigation(t *testing.T) {
	r := New()
	r.Statements["W"] = &Statement{Settlement: Settlement{Principal: 900}, Reconciler: "R", Status: "unmatched", Period: 1}
	for _, id := range []string{"A", "B"} {
		source := payrollStub{posting: Posting{Wire: "W", Amount: 450, Paid: true}}
		if code := r.Record(id, "W", "payroll", id, "R", source); code != "" {
			t.Fatal(code)
		}
	}
	if r.Statements["W"].Status != "flagged" || r.Allocation("W").Variance != 0 {
		t.Fatal("split posting was matched")
	}
	if code := r.Open("case", "W", "I", 1); code != "" {
		t.Fatal(code)
	}
	if code := r.Resolve("case", "I"); code != "variance" {
		t.Fatalf("resolve %q", code)
	}
	if code := r.Reject("case", "A", "I"); code != "" {
		t.Fatal(code)
	}
	if code := r.Record("other", "W", "payroll", "A", "R", payrollStub{}); code != "duplicate" {
		t.Fatalf("rejected receipt reuse %q", code)
	}
}

func TestAbandonPreservesAttestation(t *testing.T) {
	r := New()
	r.Statements["A"] = &Statement{Settlement: Settlement{Principal: 999999}, Period: 1, Status: "verified"}
	if r.Propose("x", "P") != "" || r.Abandon("x", "P") != "" {
		t.Fatal("abandon")
	}
	r.Statements["B"] = &Statement{Settlement: Settlement{Principal: 1}, Period: 1, Status: "verified"}
	if r.Propose("x", "P") != "duplicate" || r.Propose("y", "P") != "" {
		t.Fatal("request identity")
	}
	if r.Closes["x"].Gross != 999999 || r.Closes["y"].Gross != 1000000 {
		t.Fatal("wrong cut")
	}
}
