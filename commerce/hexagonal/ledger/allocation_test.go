package ledger

import (
	"maps"
	"strconv"
	"testing"

	"network/application"
)

func TestAllocation(t *testing.T) {
	for _, tc := range []struct {
		weights map[string]int
		amount  int
		want    map[string]int
	}{
		{map[string]int{"Z": 1, "B": 1, "A": 1}, -5, map[string]int{"Z": -1, "B": -2, "A": -2}},
		{map[string]int{"A": 2, "B": 1}, 5, map[string]int{"A": 3, "B": 2}},
		{map[string]int{"A": 10000, "B": 10000}, maxAmount, map[string]int{"A": maxAmount / 2, "B": maxAmount / 2}},
	} {
		got, s := allocate(tc.weights, tc.amount)
		if s != application.OK || !maps.Equal(got, tc.want) {
			t.Fatalf("got %v %v, want %v", got, s, tc.want)
		}
	}
}

func TestDistributionAtomicity(t *testing.T) {
	b := New()
	must := func(s application.Status) {
		t.Helper()
		if s != application.OK {
			t.Fatal(s)
		}
	}
	must(b.Group("g", "", "asset"))
	must(b.Center("c", "m"))
	must(b.Grant("p", "p", "prepare", 1))
	must(b.Journal("j", "c", "p", 1))
	for _, id := range []string{"a", "b"} {
		must(b.Account(id, "g"))
		must(b.Weight(id, "t", id, 1))
	}
	if s := b.Distribute("d", "j", "t", 1); s != "dust" {
		t.Fatal(s)
	}
	must(b.Distribute("d", "j", "t", 3))
	must(b.Redact("D~d~a"))
	must(b.Account("c", "g"))
	must(b.Weight("c", "t", "c", 1))
	if !maps.Equal(b.Distributions["d"], map[string]int{"a": 2, "b": 1}) {
		t.Fatal("split changed")
	}
	for i := 0; i < 28; i++ {
		must(b.Line(strconv.Itoa(i), "j", "a", 1))
	}
	if s := b.Distribute("over", "j", "t", 6); s != "limit" {
		t.Fatal(s)
	}
	if len(b.Lines) != 30 || b.Distributions["over"] != nil {
		t.Fatal("partial update")
	}
}
