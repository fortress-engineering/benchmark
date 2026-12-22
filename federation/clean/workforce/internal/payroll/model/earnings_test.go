package model

import "testing"

func TestChronologicalOvertimeAndFrozenThresholds(t *testing.T) {
	work := []Work{
		{Start: 31, End: 33, Wage: 103, Hours: 3, Flags: "10"},
		{Start: 1, End: 3, Wage: 101, Hours: 1, Flags: "01"},
	}
	// Hour 2 earns 101 + 51 + 101. Hour 3 is straight time plus holiday.
	got := Calculate(work, Election{Rate: 5000, Allowance: 2})
	want := Slip{Hours: 4, Overtime: 2, Holidays: 2, Gross: 715, Withheld: 357}
	if *got != want {
		t.Fatalf("got %+v want %+v", got, want)
	}
}

func TestLargeTaxProduct(t *testing.T) {
	got := Calculate([]Work{{Start: 1, End: 13, Wage: 1000000, Hours: 1, Flags: "111111111111"}}, Election{Rate: 9999})
	if got.Gross != 29500000 || got.Withheld != 29497050 {
		t.Fatalf("bad withholding %+v", got)
	}
}
