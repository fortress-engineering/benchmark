package rental

import "testing"

func TestValueCappedAtSalvage(t *testing.T) {
	c := Class{Cost: 1000000, Salvage: 1, Life: 36500}
	a := Asset{Commission: 5}
	for day, want := range map[int]int{5: 0, 6: 27, 36504: 999971, 36505: 999999, 365000: 999999} {
		v := c.value(&a, day)
		if v.Accumulated != want || v.Book != c.Cost-want {
			t.Fatalf("day %d got %+v", day, v)
		}
	}
}
