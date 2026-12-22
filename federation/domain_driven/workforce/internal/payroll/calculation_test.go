package payroll

import "testing"

func TestChronologicalThresholdAndPerHourRounding(t *testing.T) {
	terms := election{Rate: 5000, Allowance: 2}
	s := terms.calculate([]work{
		{Start: 20, End: 22, Wage: 3, Contracted: 2, Flags: "01"},
		{Start: 3, End: 5, Wage: 4, Contracted: 1, Flags: "00"},
	})
	// The first two hours earn 4 + 6. The last two earn 5 + 8.
	if *s != (slip{Hours: 4, Overtime: 3, Holidays: 1, Gross: 23, Withheld: 11, Net: 12}) {
		t.Fatalf("%+v", s)
	}
}

func TestLargeWithholdingProduct(t *testing.T) {
	s := (election{Rate: 9999}).calculate([]work{
		{Start: 1, End: 13, Wage: 1000000, Contracted: 12, Flags: "111111111111"},
	})
	if s.Gross != 24000000 || s.Net != 2400 {
		t.Fatalf("%+v", s)
	}
}
