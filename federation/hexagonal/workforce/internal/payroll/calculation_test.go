package payroll

import "testing"

func TestChronologicalOvertimeAndElection(t *testing.T) {
	// The threshold rises for the last shift, after an overtime holiday.
	// Import order is deliberately reversed.
	work := []*Contribution{
		{Start: 18, End: 20, Wage: 99, Contract: 4, Flags: "00"},
		{Start: 3, End: 5, Wage: 101, Contract: 1, Flags: "01"},
	}
	slip := calculate(work, Election{Rate: 5000, Allowance: 1})
	want := Slip{Worked: 4, Overtime: 1, Holiday: 1, Gross: 552, Withheld: 276}
	if *slip != want {
		t.Fatalf("got %+v, want %+v", slip, want)
	}
	if s := calculate(work, Election{Rate: 10000, Allowance: 1000}); s.Withheld != 0 {
		t.Fatalf("negative taxable excess %+v", s)
	}
}

func TestRecalculationAndVoid(t *testing.T) {
	l := New()
	l.Profiles["P"] = &Profile{Worker: "W", Status: "blocked"}
	l.Sources["S"] = &Contribution{Run: "R", Shift: "A", Identity: "P", Start: 1, End: 3, Wage: 1000000, Contract: 1, Flags: "11", Status: "included"}
	if l.Start("R", "Co", "A", 1) != "ok" || l.Calculate("R") != "blocked" || l.Slip("R", "P") != nil {
		t.Fatal("blocked profile")
	}
	if l.Block("P", false) != "ok" || l.Calculate("R") != "ok" || l.Slip("R", "P").Net() != 4500000 {
		t.Fatal("first calculation")
	}
	if l.Reopen("R") != "ok" || l.Slip("R", "P") != nil {
		t.Fatal("old slip survived reopening")
	}
	if l.Change("P", Election{Rate: 9999}) != "ok" || l.Calculate("R") != "ok" || l.Slip("R", "P").Net() != 450 {
		t.Fatal("withholding overflow")
	}
	if l.Void("R") != "ok" || l.Slip("R", "P").Net() != 450 || l.Start("R2", "Co", "A", 1) != "ok" {
		t.Fatal("void should preserve old slips and allow a new run")
	}
}
