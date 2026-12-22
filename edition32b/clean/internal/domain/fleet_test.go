package domain

import (
	"slices"
	"testing"
)

func TestFleetPathTieBreaks(t *testing.T) {
	n := RoadNetwork{
		Terminals: map[string]*Terminal{"A": {Kind: "cold"}, "B": {Kind: "dry"}, "C": {Kind: "cold"}},
		Lanes: map[string]*Lane{
			"Z":   {Origin: "A", Destination: "C", Days: 2, Toll: 10, Distance: 1},
			"L1":  {Origin: "A", Destination: "B", Days: 1, Toll: 7, Distance: 8},
			"L10": {Origin: "A", Destination: "B", Days: 1, Toll: 7, Distance: 1},
			"X":   {Origin: "B", Destination: "C", Days: 1, Toll: 3, Distance: 9},
			"B":   {Origin: "A", Destination: "C", Days: 3, Toll: 1, Distance: 1},
		},
	}
	check := func(kind string, distance int, ids ...string) {
		t.Helper()
		r, err := n.Path("A", "C", kind)
		if err != "" || !slices.Equal(r.Lanes, ids) || r.Distance != distance {
			t.Fatal(r, err)
		}
	}
	check("dry", 17, "L1", "X")
	check("cold", 1, "Z")
	n.Lanes["Z"].Toll = 9
	check("dry", 1, "Z")
	n.Lanes["Z"].Blocked = true
	check("dry", 17, "L1", "X")
}

func TestFleetRollingWindow(t *testing.T) {
	d := Driver{Kind: "long", Expiry: 100, Allowance: 200}
	calendar := DispatchCalendar{
		"first":   {Driver: "D", Planned: 2, Due: 3, Distance: 100, Status: "complete"},
		"last":    {Driver: "D", Planned: 8, Due: 9, Distance: 100, Status: "planned"},
		"ignored": {Driver: "D", Planned: 5, Due: 6, Distance: 100, Status: "cancelled"},
	}
	plan := func(day int) Fault {
		return calendar.Plan(&Journey{Driver: "D", Planned: day}, Lane{Days: 1, Distance: 100}, d, 4)
	}
	if plan(5) != "hours" || plan(7) != "busy" || plan(10) != "" {
		t.Fatal("rolling or inclusive booking boundary")
	}
	s := calendar.Schedule("D", d, 4, nil)
	if s.Next != 8 || s.Peak != 200 {
		t.Fatal(s)
	}
}

func TestFleetCostReconciliation(t *testing.T) {
	j := Journey{Weight: 6, Status: "arrived"}
	m := Manifest{"z": {Status: "lost", Units: 1, PieceWeight: 3}, "b": {Status: "stocked", Units: 1, PieceWeight: 2}, "a": {Status: "stocked", Units: 1, PieceWeight: 1}}
	if err := j.Finish(m, Lane{Distance: 3, Toll: 2}, Vehicle{Rate: 3}); err != "" {
		t.Fatal(err)
	}
	if j.Freight != 11 || m["a"].Freight != 1 || m["b"].Freight != 4 || m["z"].Freight != 6 {
		t.Fatal("wrong cumulative freight split")
	}
}
