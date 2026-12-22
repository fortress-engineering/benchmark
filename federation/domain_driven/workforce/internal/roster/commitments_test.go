package roster

import "testing"

func TestHoursProratedOnWeekBoundary(t *testing.T) {
	s := New()
	for id, start := range map[string]int{"a": 1, "b": 23, "c": 45, "d": 67, "e": 89} {
		s.Shifts[id] = &shift{Worker: "W", Planned: interval{start, start + 12}, Status: "approved"}
	}
	if got := s.checkWorkload("W", interval{168, 170}); got != "hours" {
		t.Fatal(got)
	}
	if got := s.checkWorkload("W", interval{169, 181}); got != "" {
		t.Fatal(got)
	}
	s.Shifts["e"].Planned.End--
	if got := s.checkWorkload("W", interval{168, 180}); got != "" {
		t.Fatal(got)
	}
}
