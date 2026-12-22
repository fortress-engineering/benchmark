package continuity

import (
	"fmt"
	"strconv"

	"network/wire"
)

type incident struct {
	Facility, Reporter, Kind, Status, Worker string
	Opened, TargetHours, Cost, Closed        int
}

func (s *outageRegister) hasIncident(id string) bool {
	for _, e := range s.Incidents {
		if e.Facility == id && e.Status != "closed" {
			return true
		}
	}
	return false
}

func (s *outageRegister) report(c wire.Command) wire.Result {
	if s.Incidents[c.ID] != nil {
		return result("duplicate")
	}
	f := s.Facilities[c.Ref]
	if f == nil {
		return result("missing")
	}
	if f.Status != "operating" {
		return result("conflict")
	}
	if c.Kind != "outage" && c.Kind != "fire" {
		return result("invalid")
	}
	if s.hasIncident(c.Ref) {
		return result("busy")
	}
	s.Incidents[c.ID] = &incident{Facility: c.Ref, Reporter: c.Actor, Kind: c.Kind, Status: "reported", Opened: s.Now}
	return result("ok")
}

func (s *outageRegister) overdue() wire.Result {
	out := make(map[string]string)
	for id, e := range s.Incidents {
		excess := s.Now - e.Opened - e.TargetHours
		if e.Status != "closed" && e.TargetHours > 0 && excess > 0 {
			out[id] = strconv.Itoa(excess)
		}
	}
	return rows(out)
}

func (s *outageRegister) handleIncident(c wire.Command, call wire.Call) wire.Result {
	e := s.Incidents[c.ID]
	if e == nil {
		return result("missing")
	}
	origin := s.Facilities[e.Facility]
	switch c.Op {
	case "event":
		return row(c.ID, fmt.Sprintf("%s:%s:%d:%s:%d:%s:%d:%d", e.Facility, e.Reporter, e.Opened, e.Status, e.TargetHours, identifier(e.Worker), e.Cost, e.Closed))
	case "finding":
		if e.Status != "closed" {
			return result("conflict")
		}
		duration := e.Closed - e.Opened
		value := fmt.Sprintf("%s:%s:%d:%d:%d:%d", origin.Asset, origin.Unit, e.Opened, e.Closed, max(0, duration-e.TargetHours), e.Cost)
		if c.Version != 1 {
			value += ":" + strconv.Itoa(duration*origin.Rate)
		}
		return row(c.ID, value)
	case "triage":
		if e.Status != "reported" {
			return result("conflict")
		}
		if c.Actor != origin.Custodian {
			return result("denied")
		}
		if c.Units < 1 || c.Units > 720 {
			return result("invalid")
		}
		e.TargetHours, e.Status = c.Units, "assessed"
	case "dispatch":
		return s.dispatch(e, origin, c, call)
	case "recall":
		if e.Status != "assigned" && e.Status != "repairing" {
			return result("conflict")
		}
		if c.Actor != origin.Custodian {
			return result("denied")
		}
		e.Worker, e.Status = "", "assessed"
	case "begin":
		if e.Status != "assigned" {
			return result("conflict")
		}
		if c.Ref != e.Worker {
			return result("denied")
		}
		e.Status = "repairing"
	case "restore":
		if e.Status != "repairing" {
			return result("conflict")
		}
		if c.Ref != e.Worker {
			return result("denied")
		}
		if c.Amount < 0 || c.Amount > 1_000_000-e.Cost {
			return result("invalid")
		}
		e.Cost += c.Amount
		e.Status = "checking"
	case "verify":
		if e.Status != "checking" {
			return result("conflict")
		}
		if c.Actor == e.Reporter || c.Actor == origin.Custodian {
			return result("separation")
		}
		switch c.Kind {
		case "retry":
			e.Status = "repairing"
		case "pass":
			// Closed incidents retain their worker for the event record.
			e.Status, e.Closed = "closed", s.Now
		default:
			return result("invalid")
		}
	}
	return result("ok")
}

func (s *outageRegister) dispatch(e *incident, origin *facility, c wire.Command, call wire.Call) wire.Result {
	if e.Status != "assessed" {
		return result("conflict")
	}
	cert, r := projection(call, "roster", "credential", c.Key, 4)
	if r.Code != "ok" {
		return r
	}
	if cert[0] != c.Ref || cert[1] != origin.Kind {
		return result("mismatch")
	}
	if cert[3] != "current" {
		return result("conflict")
	}
	if number(cert[2]) < (s.Now-1)/24+1 {
		return result("expired")
	}
	for _, other := range s.Incidents {
		if other.Worker == c.Ref && other.Status != "closed" {
			return result("busy")
		}
	}
	e.Worker, e.Status = c.Ref, "assigned"
	return result("ok")
}
