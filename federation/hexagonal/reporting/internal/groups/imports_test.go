package groups

import "testing"

type feed map[string]Movement

func (f feed) Owner(string) (string, string, string)          { return "U", "C", "" }
func (f feed) Movements(string) (map[string]Movement, string) { return f, "" }
func (f feed) Origin(string) (string, string, string)         { return "trade", "S", "" }

func TestFrozenStakeAndSignedExtremes(t *testing.T) {
	movements := feed{"sale": {Book: "B", Delta: 1000000}, "credit": {Book: "B", Delta: -1000000}}
	r := New()
	for _, failure := range []string{
		r.Group("G", "Officer", "EUR"),
		r.Member("M", "G", "B", 3333, movements),
		r.Open("P", "G", "Cut", "Preparer"),
		r.Stake("M", 10000),
		r.Rate("P", "M", 50000),
		r.Gather("P", movements),
	} {
		if failure != "" {
			t.Fatal(failure)
		}
	}
	for id, sign := range map[string]int64{"sale": 1, "credit": -1} {
		v := r.Packs["P"].Imports[id]
		if v.Converted != sign*5000000 || v.Owned != sign*1666500 {
			t.Fatalf("%s %+v", id, v)
		}
	}
}
