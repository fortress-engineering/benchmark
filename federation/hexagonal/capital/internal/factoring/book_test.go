package factoring

import "testing"

type salesStub struct{ InvoiceRow Invoice }

func (s salesStub) Invoice(string) (Invoice, string) { return s.InvoiceRow, "" }

type signStub struct{}

func (signStub) Release(string, string, string, string, int64) string { return "" }

func TestFrozenTermsAndReservations(t *testing.T) {
	b := New()
	b.Facilities["F"] = &Facility{Status: "available", Underwriter: "U", Terms: Terms{Limit: 400, Margin: 5000, Fee: 50}}
	invoice := salesStub{Invoice{Buyer: "B", Base: 1000000961, Paid: 1000000000, Open: true, Due: 40}}
	check := func(code, want string) {
		t.Helper()
		if code != want {
			t.Fatalf("got %q want %q", code, want)
		}
	}
	check(b.Cap("C", "F", "B", 300), "")
	check(b.Apply("A", "C", "i", "R", invoice), "")
	check(b.Apply("B", "C", "j", "R", invoice), "")
	check(b.Revise("F", Terms{Limit: 400, Margin: 7000, Fee: 80}), "")
	if l := b.Loans["A"]; l.Maximum != 480 || l.Rate != 50 || l.Margin != 5000 {
		t.Fatalf("terms %+v", l)
	}
	check(b.Approve("A", "U", "M", 481, nil), "invalid")
	check(b.Approve("A", "U", "M", 280, signStub{}), "")
	check(b.Adjust("C", 279), "exposure")
	check(b.Revise("F", Terms{Limit: 279, Margin: 1}), "limit")
	check(b.Approve("B", "U", "M", 121, nil), "limit")
	check(b.Approve("B", "U", "M", 21, nil), "exposure")
	check(b.Loans["A"].Withdraw("R"), "")
	check(b.Approve("B", "U", "M", 300, signStub{}), "")
	if n := b.Committed("F", ""); n != 300 {
		t.Fatalf("committed %d", n)
	}
}

func TestPortfolioIncludesTerminalAccountsAndAccruesDuringDispute(t *testing.T) {
	b := New()
	b.Today = 365000
	b.Facilities["F"] = &Facility{Underwriter: "U"}
	b.Caps["S"] = &Sublimit{Facility: "F", Buyer: "X"}
	b.Caps["T"] = &Sublimit{Facility: "G", Buyer: "Y"}
	b.Loans["A"] = &Loan{Sublimit: "S", Start: 1, Due: 20, ChargedTo: 1, Status: "disputed", Rate: 100, PrincipalDue: 900000, UnpaidFee: 5}
	b.Loans["B"] = &Loan{Sublimit: "S", Start: 1, Status: "released"}
	b.Loans["C"] = &Loan{Sublimit: "T", Start: 1, Status: "live"}
	b.Loans["D"] = &Loan{Sublimit: "S", Status: "approved", Principal: 3}
	p := b.Portfolio("F")
	if len(p) != 2 || p["B"].Status != "released" || p["A"].Fee != 3284991005 || b.Committed("F", "S") != 900003 {
		t.Fatalf("positions %+v", p)
	}
	if code := b.WriteOff("A", "auditor"); code != "" {
		t.Fatal(code)
	}
	if a := b.Portfolio("F")["A"]; a.Loss != 3285891005 || a.Fee != 0 || a.Principal != 0 || b.Committed("F", "S") != 3 {
		t.Fatalf("loss %+v", a)
	}
}
