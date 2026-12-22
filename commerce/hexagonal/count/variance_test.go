package count

import "testing"

func TestBothToleranceLimits(t *testing.T) {
	p := Policy{Tolerance: 10, Value: 100000, BasisPoints: 1000}
	for _, c := range []struct {
		before, actual int
		within         bool
	}{
		{0, 0, true}, {0, 1, false}, {100, 90, true}, {100, 110, true},
		{99, 109, false}, {1000, 1011, false}, {1000000, 0, false},
	} {
		v := p.evaluate(c.before, c.actual)
		if v.Within != c.within || v.Value != (c.actual-c.before)*100000 {
			t.Fatal(c, v)
		}
	}
}
