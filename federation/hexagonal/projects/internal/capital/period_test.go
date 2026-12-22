package capital

import (
	"maps"
	"testing"
)

type localOffice struct{}

func (localOffice) Certificate(string) (Certificate, string) {
	return Certificate{"C", "U", "M", 110}, "ok"
}
func (localOffice) SignCommission(string, string, string, string, int) string { return "ok" }

func check(t *testing.T, got, want string) {
	t.Helper()
	if got != want {
		t.Fatalf("got %s, want %s", got, want)
	}
}

func commissioned(t *testing.T) *Register {
	t.Helper()
	r := New()
	check(t, r.Acquire("A", "P", "O", localOffice{}), "ok")
	check(t, r.Component("X", "A", 110, 0, 1), "ok")
	check(t, r.Remove("X"), "ok")
	check(t, r.Component("Y", "A", 110, 10, 3), "ok")
	check(t, r.Activate("A", "I", "R", localOffice{}), "ok")
	return r
}

func TestReassessmentResetsBasisAndFloors(t *testing.T) {
	r := commissioned(t)
	initial, code := r.Schedule("Y")
	check(t, code, "ok")
	if !maps.Equal(initial, map[int]int{1: 33, 2: 33, 3: 34}) {
		t.Fatal(initial)
	}
	check(t, r.Charge("Y"), "ok")
	check(t, r.Assess("V", "Y", "O", 61, 2), "posted")
	check(t, r.Close("Jan"), "ok")
	check(t, r.Assess("V", "Y", "O", 61, 2), "ok")
	check(t, r.Close("Feb"), "pending")
	check(t, r.Charge("Y"), "pending")
	check(t, r.Decide("V", "I", "approve"), "ok")
	revised, code := r.Schedule("Y")
	check(t, code, "ok")
	if !maps.Equal(revised, map[int]int{2: 25, 3: 26}) {
		t.Fatal(revised)
	}
	check(t, r.Charge("Y"), "ok")
	check(t, r.Close("Feb"), "ok")
	check(t, r.Charge("Y"), "ok")
	check(t, r.Undo("Y", "I"), "denied")
	check(t, r.Undo("Y", "O"), "ok")
	_, code = r.Detail("Y", 3)
	check(t, code, "missing")
	check(t, r.Close("Mar"), "incomplete")
	check(t, r.Charge("Y"), "ok")
	check(t, r.Close("Mar"), "ok")
	p := r.Parts["Y"]
	if p.Status != "mature" || p.Book != 10 || p.Accumulated != 84 || p.Impaired != 16 {
		t.Fatal(p)
	}
	check(t, r.Dispose("Y", "I", 8), "ok")
	check(t, r.Close("Apr"), "ok")
	if r.Assets["A"].Status != "retired" {
		t.Fatal(r.Assets["A"])
	}
	for id, want := range map[string]Statement{
		"Jan": {1, 110, 33, 0, 77, 0}, "Feb": {2, 110, 25, 16, 36, 0},
		"Mar": {3, 110, 26, 0, 10, 0}, "Apr": {4, 0, 0, 0, 0, -2},
	} {
		if got := *r.Seals[id]; got != want {
			t.Fatalf("%s got %+v, want %+v", id, got, want)
		}
	}
}

func TestZeroChargeAndLastMonth(t *testing.T) {
	r := commissioned(t)
	r.Month = 1199
	check(t, r.Assess("V", "Y", "O", 10, 4), "ok")
	check(t, r.Decide("V", "I", "approve"), "ok")
	check(t, r.Charge("Y"), "ok")
	schedule, code := r.Schedule("Y")
	check(t, code, "ok")
	if !maps.Equal(schedule, map[int]int{1200: 0}) {
		t.Fatal(schedule)
	}
	check(t, r.Close("End"), "ok")
	check(t, r.Close("Beyond"), "incomplete")
	check(t, r.Charge("Y"), "ok")
	check(t, r.Close("Beyond"), "limit")
	check(t, r.Undo("Y", "O"), "ok")
	check(t, r.Dispose("Y", "I", 12), "ok")
}
