package delivery

import (
	"maps"
	"testing"
)

type localOffice struct{}

func (localOffice) Unit(string) (string, bool, string)                     { return "company", true, "ok" }
func (localOffice) SignRelease(string, string, string, string, int) string { return "ok" }

func check(t *testing.T, got, want string) {
	t.Helper()
	if got != want {
		t.Fatalf("got %s, want %s", got, want)
	}
}

func TestDiamondAndCycle(t *testing.T) {
	p := New()
	check(t, p.Charter("P", "U", "M", 100, 8, localOffice{}), "ok")
	check(t, p.Freeze("P", 1), "empty")
	for id, length := range map[string]int{"A": 2, "B": 4, "C": 1, "D": 2} {
		check(t, p.AddTask(id, "P", "labor", length, 20), "ok")
	}
	for _, edge := range [][2]string{{"B", "A"}, {"C", "A"}, {"D", "B"}, {"D", "C"}} {
		check(t, p.Precede(edge[0], edge[1]), "ok")
	}
	check(t, p.Precede("D", "D"), "cycle")
	check(t, p.Precede("A", "D"), "cycle")
	check(t, p.Precede("D", "C"), "duplicate")
	check(t, p.Freeze("P", 2), "late")
	want := map[string]Dates{"A": {1, 2, 1}, "B": {3, 6, 3}, "C": {3, 3, 6}, "D": {7, 8, 7}}
	dates, code := p.Plan("P", 1)
	check(t, code, "ok")
	if !maps.Equal(dates, want) {
		t.Fatalf("dates %v, want %v", dates, want)
	}
	check(t, p.Detach("D", "B"), "ok")
	check(t, p.Detach("D", "B"), "missing")
	check(t, p.Freeze("P", 2), "ok")
	if got := p.Projects["P"].Baseline["D"]; got != (Dates{5, 6, 7}) {
		t.Fatal(got)
	}
}

func TestDelayedPredecessorAndBudgetCapture(t *testing.T) {
	p := New()
	check(t, p.Charter("P", "U", "M", 100, 3, localOffice{}), "ok")
	check(t, p.AddTask("A", "P", "materials", 1, 40), "ok")
	check(t, p.AddTask("B", "P", "labor", 1, 40), "ok")
	check(t, p.Precede("B", "A"), "ok")
	check(t, p.Freeze("P", 1), "ok")
	check(t, p.Release("P", "Q", "R", localOffice{}), "ok")
	check(t, p.Start("B", "L"), "early")
	check(t, p.Advance(4), "ok")
	check(t, p.Start("B", "L"), "blocked")
	check(t, p.Start("A", "L"), "ok")
	check(t, p.Change("X", "A", "M", 11), "ok")
	check(t, p.Change("Y", "A", "M", 11), "ok")
	check(t, p.Decide("X", "Q", "accept"), "ok")
	check(t, p.Decide("Y", "Q", "accept"), "stale")
	check(t, p.Update("A", "L", 100), "ok")
	check(t, p.Check("A", "Q", "rework"), "ok")
	got, code := p.Report("P")
	check(t, code, "ok")
	if got != (Performance{80, 25, 0}) {
		t.Fatal(got)
	}
	check(t, p.Update("A", "L", 100), "ok")
	check(t, p.Check("A", "Q", "pass"), "ok")
	check(t, p.Start("B", "L"), "blocked")
	check(t, p.Advance(5), "ok")
	check(t, p.Start("B", "L"), "ok")
	check(t, p.Update("B", "L", 100), "ok")
	check(t, p.Check("B", "Q", "pass"), "ok")
	check(t, p.Close("P"), "pending")
	check(t, p.Decide("Y", "Q", "deny"), "ok")
	check(t, p.Close("P"), "ok")
}
