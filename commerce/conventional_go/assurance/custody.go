package assurance

import "network/wire"

type hold struct {
	Incident, Site              string
	Units                       int
	Status, Decision, Inspector string
}

func (s *state) requestHold(c wire.Command) wire.Result {
	if s.Holds[c.ID] != nil {
		return result("duplicate")
	}
	i := s.Incidents[c.Ref]
	if i == nil {
		return result("missing")
	}
	if i.Status != "active" {
		return result("conflict")
	}
	if i.Severity == "advisory" {
		return result("excluded")
	}
	if c.Units < 1 || c.Units > 10000 {
		return result("invalid")
	}
	if c.Units > s.compliance(c.Ref).Free {
		return result("excess")
	}
	s.Holds[c.ID] = &hold{Incident: c.Ref, Site: c.Site, Units: c.Units, Status: "requested"}
	return result("ok")
}

func (s *state) custody(c wire.Command, call wire.Call) wire.Result {
	h := s.Holds[c.ID]
	if h == nil {
		return result("missing")
	}
	i := s.Incidents[h.Incident]
	switch c.Op {
	case "custody":
		return row(c.ID, h.Incident, h.Site, h.Units, h.Status, h.Decision, h.Inspector)
	case "isolate":
		if h.Status == "held" {
			return result("ok")
		}
		if h.Status != "requested" {
			return result("conflict")
		}
		r := contact(call, "warehouse", wire.Command{Op: "reserve", ID: "Q~" + c.ID, Site: h.Site, SKU: i.SKU, Units: h.Units})
		if r.Code != "ok" && r.Code != "duplicate" {
			return r
		}
		h.Status = "held"
	case "grade":
		if h.Status != "held" {
			return result("conflict")
		}
		if !i.independent(c.Actor) {
			return result("forbidden")
		}
		if c.Kind != "destroy" && (c.Kind != "release" || i.Severity == "critical") {
			return result("invalid")
		}
		h.Status, h.Decision, h.Inspector = "graded", c.Kind, c.Actor
	case "dispose":
		if h.Status == "resolved" {
			return result("ok")
		}
		if h.Status != "graded" {
			return result("conflict")
		}
		op := "dispatch"
		if h.Decision == "release" {
			op = "cancel"
		}
		// The sealed decision and exclusive Q~ reservation make a terminal
		// conflict proof that this exact disposition already committed.
		r := contact(call, "warehouse", wire.Command{Op: op, ID: "Q~" + c.ID})
		if r.Code != "ok" && r.Code != "conflict" {
			return r
		}
		h.Status = "resolved"
	}
	return result("ok")
}
