package model

import "testing"

func TestWeeklyLimitSplitAndPeak(t *testing.T) {
	c := Calendar{}
	for i, start := range []int{1, 23, 45, 67, 89} {
		c[string(rune('a'+i))] = &Shift{Worker: "W", Office: "O", Planned: Interval{start, start + 12}, Status: "approved"}
	}
	s := &Shift{Worker: "W", Office: "O", Planned: Interval{168, 180}, Status: "offered"}
	if got := c.Availability(s); got != "hours" {
		t.Fatalf("hour 168 should exceed week one, got %q", got)
	}
	c["e"].Planned.End--
	if got := c.Availability(s); got != "" {
		t.Fatalf("60 plus 11 in following week: %q", got)
	}
	c["x"] = &Shift{Worker: "V", Office: "O", Planned: Interval{12, 14}, Status: "working"}
	if c.Peak("O", Interval{1, 13}) != 2 || c.Peak("O", Interval{13, 14}) != 1 {
		t.Fatal("incorrect capacity at touching boundary")
	}
	c["x"].Status = "absent"
	if c.Peak("O", Interval{1, 14}) != 1 {
		t.Fatal("absence counted as committed")
	}
}
