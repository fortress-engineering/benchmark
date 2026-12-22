package fleet

import (
	"network/application"
	"slices"
	"testing"
)

func TestPathUsesLaneSequenceAndFiltersCold(t *testing.T) {
	f := New()
	for _, id := range []string{"A", "B", "C"} {
		f.AddTerminal(id, "cold", 10)
	}
	f.AddTerminal("D", "dry", 10)
	f.AddLane("fast", "A", "D", 1, 1, 1)
	f.AddLane("end", "D", "C", 1, 1, 1)
	f.AddLane("aa", "A", "C", 2, 8, 2)
	f.AddLane("a", "A", "B", 1, 5, 10)
	f.AddLane("b", "B", "C", 1, 3, 20)
	f.AddLane("c", "B", "C", 1, 3, 1)
	f.AddLane("loop", "B", "A", 1, 1, 1)
	p, s := f.Path("A", "C", "cold")
	if s != application.OK || p.Days != 2 || p.Toll != 8 || p.Distance != 30 || !slices.Equal(p.Lanes, []string{"a", "b"}) {
		t.Fatal(p, s)
	}
	f.SetEmbargo("a", true)
	if p, _ := f.Path("A", "C", "cold"); !slices.Equal(p.Lanes, []string{"aa"}) {
		t.Fatal(p)
	}
	if p, _ := f.Path("A", "C", "dry"); p.Toll != 2 {
		t.Fatal(p)
	}
}

func TestRollingWindowsAndInclusiveSlots(t *testing.T) {
	f := New()
	f.AddTerminal("A", "dry", 10)
	f.AddTerminal("B", "dry", 10)
	f.AddLane("L", "A", "B", 1, 2, 80)
	f.Vehicle("V", "dry", 10, 1)
	f.License("D", "local", 100, 160)
	plan := func(id string, day int, want application.Status) {
		t.Helper()
		if got := f.Plan(id, "L", "V", "D", day); got != want {
			t.Fatalf("day %d got %s want %s", day, got, want)
		}
	}
	plan("later", 8, "ok")
	plan("first", 2, "ok")
	plan("middle", 5, "hours")
	plan("touch", 3, "busy")
	f.Withdraw("first")
	plan("middle", 5, "ok")
	plan("early", 1, "ok")
	f.Advance(2)
	if d, _ := f.Schedule("D", nil); d.Peak != 160 || d.Next != 5 {
		t.Fatal(d)
	}
}
