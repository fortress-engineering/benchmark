package roster

import "testing"

type company struct{}

func (company) Unit(string) (Unit, string) { return Unit{Company: "Co", Active: true}, "ok" }

func require(t *testing.T, got, want string) {
	t.Helper()
	if got != want {
		t.Fatalf("got %s, want %s", got, want)
	}
}

func calendar(t *testing.T) *Schedule {
	t.Helper()
	s := New()
	require(t, s.OpenOffice("O", "U", "B", 1, company{}), "ok")
	for _, worker := range []string{"A", "D"} {
		require(t, s.Hire(worker, "O", worker, Terms{100, 40}), "ok")
		require(t, s.Certify(worker, worker, "Sort", 365000), "ok")
	}
	return s
}

func offer(t *testing.T, s *Schedule, id, worker string, start, hours int) {
	t.Helper()
	require(t, s.Vacancy(id, "O", "Sort", start, hours), "ok")
	require(t, s.Offer(id, worker), "ok")
}

func TestRestLeaveAndCapacity(t *testing.T) {
	s := calendar(t)
	require(t, s.Request("L", "A", 1, 12), "ok")
	require(t, s.Decide("L", "B", "grant"), "ok")
	offer(t, s, "leave", "A", 12, 1)
	require(t, s.Publish("leave", "B"), "absent")
	offer(t, s, "first", "A", 13, 12)
	require(t, s.Publish("first", "B"), "ok")
	offer(t, s, "second", "A", 35, 1)
	require(t, s.Publish("second", "B"), "ok")
	offer(t, s, "overlap", "A", 24, 2)
	require(t, s.Publish("overlap", "B"), "overlap")
	require(t, s.Cancel("second"), "ok")
	offer(t, s, "rest", "A", 34, 1)
	require(t, s.Publish("rest", "B"), "rest")
	offer(t, s, "other", "D", 24, 2)
	require(t, s.Publish("other", "B"), "capacity")
	require(t, s.Limit("O", 2), "ok")
	require(t, s.Publish("other", "B"), "ok")
	require(t, s.Limit("O", 1), "capacity")
	require(t, s.Cancel("first"), "ok")
	require(t, s.Limit("O", 1), "ok")
	if load, code := s.Load("O", 26); code != "ok" || len(load) != 0 {
		t.Fatal("end is exclusive")
	}
}

func TestProratedWeekLimitAndHourCeiling(t *testing.T) {
	s := calendar(t)
	for i, id := range []string{"a", "b", "c", "d", "e"} {
		offer(t, s, id, "A", 1+22*i, 12)
		require(t, s.Publish(id, "B"), "ok")
	}
	offer(t, s, "spill", "A", 168, 2)
	require(t, s.Publish("spill", "B"), "hours")
	offer(t, s, "newweek", "A", 169, 12)
	require(t, s.Publish("newweek", "B"), "ok")
	require(t, s.Advance(1000000), "ok")
	require(t, s.Vacancy("last", "O", "Sort", 1000000, 2), "invalid")
	offer(t, s, "last", "A", 1000000, 1)
	require(t, s.Publish("last", "B"), "ok")
	require(t, s.Enter("last", "A"), "ok")
	require(t, s.Exit("last", "A"), "early")
}
