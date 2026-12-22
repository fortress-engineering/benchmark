package telemetry

import "testing"

type localFacilities map[string]Facility

func (sites localFacilities) Facility(id string) (Facility, string) {
	f, ok := sites[id]
	if !ok {
		return Facility{}, "missing"
	}
	return f, ""
}

func TestMeterAdmissionAndBoundary(t *testing.T) {
	sites := localFacilities{"F": {Unit: "U"}}
	s := New()
	if err := s.Install(sites, "M", "F", "O", 5); err != "conflict" {
		t.Fatal(err)
	}
	sites["F"] = Facility{Unit: "U", Operating: true}
	if err := s.Install(sites, "M", "F", "O", 5); err != "" {
		t.Fatal(err)
	}
	if err := s.Open("W", "M", 96, 2); err != "invalid" {
		t.Fatal(err)
	}
	if err := s.Open("W", "M", 2, 1); err != "gap" {
		t.Fatal(err)
	}
	if err := s.Open("W", "M", 1, 96); err != "" {
		t.Fatal(err)
	}
	if err := s.Open("Other", "M", 1, 96); err != "pending" {
		t.Fatal(err)
	}
	if err := s.Isolate("M"); err != "" {
		t.Fatal(err)
	}
	if err := s.Upgrade("M", "O"); err != "" {
		t.Fatal(err)
	}
	if err := s.Packet("R", "M", 1, 2, Flow{Export: 5}); err != "conflict" {
		t.Fatal(err)
	}
	if err := s.Reconnect("M"); err != "" {
		t.Fatal(err)
	}
	if err := s.Packet("R", "M", 1, 2, Flow{Export: 5}); err != "" {
		t.Fatal(err)
	}
	if s.Readings["R"].Status != "suspect" {
		t.Fatal("net export over threshold")
	}
	if err := s.Propose("W", "O"); err != "incomplete" {
		t.Fatal(err)
	}
}
