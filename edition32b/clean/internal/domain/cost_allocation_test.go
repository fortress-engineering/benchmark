package domain

import (
	"maps"
	"testing"
)

func TestCostAllocation(t *testing.T) {
	w := Weights{"B": 2, "A": 2, "C": 1}
	for _, sign := range []int{-1, 1} {
		got, f := w.Split(sign * 9)
		want := map[string]int{"A": 4 * sign, "B": 3 * sign, "C": 2 * sign}
		if f != "" || !maps.Equal(got, want) {
			t.Fatal(got, f)
		}
	}
	if _, f := w.Split(2); f != "dust" {
		t.Fatal(f)
	}
	if _, f := w.Split(-1_000_000_000_001); f != Invalid {
		t.Fatal(f)
	}
	shares, f := Weights{"Z": 10000, "A": 10000}.Split(maxCents)
	if f != "" || shares["Z"] != maxCents/2 {
		t.Fatal(shares, f)
	}
	j := NewJournal("center", "actor", 1)
	for i := 0; i < 31; i++ {
		id := string(rune('A' + i))
		if j.AddLine(id, "A", 1) != "" || j.Redact(id) != "" {
			t.Fatal(id)
		}
	}
	if f := j.Distribute("d", shares); f != "limit" || len(j.Lines) != 31 {
		t.Fatal(f, j)
	}
}
