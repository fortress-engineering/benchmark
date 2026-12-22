package domain

import "testing"

func TestGraduatedMeteredRates(t *testing.T) {
	p := MeteredPlan{Status: "active", Duration: 3, Flat: 101, Included: 2, BasisPoints: 1000}
	if p.Seal() != "empty" || p.AddBand(3, 10) != "" || p.AddBand(3, 20) != Invalid || p.AddBand(5, 4) != "" || p.Seal() != "" {
		t.Fatal(p)
	}
	for n, want := range map[int]int{0: 111, 2: 111, 3: 122, 5: 144, 6: 148, 7: 152} {
		got, f := p.Price(n)
		if f != "" || got.Total() != want {
			t.Fatalf("usage %d: %+v %v", n, got, f)
		}
	}
	if _, f := p.Price(8); f != "ceiling" {
		t.Fatal(f)
	}
	p = MeteredPlan{Status: "sealed", Flat: 1_000_000, BasisPoints: 10_000, Bands: []RateBand{{Upper: 10_000_000, Rate: 10_000}}}
	v, f := p.Price(10_000_000)
	if f != "" || v.Total() != 200_002_000_000 {
		t.Fatal(v, f)
	}
}
