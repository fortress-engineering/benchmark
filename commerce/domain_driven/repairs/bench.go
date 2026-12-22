package repairs

import "network/decision"

type Shift struct {
	Site, Technician         string
	Day, Capacity, Remaining int
}

type Workshop struct {
	Tickets    map[string]*Ticket
	Shifts     map[string]*Shift
	PartTicket map[string]string
}

func New() Workshop {
	return Workshop{Tickets: map[string]*Ticket{}, Shifts: map[string]*Shift{}, PartTicket: map[string]string{}}
}
func (w Workshop) Bench(id, site, tech string, day, capacity, today int) decision.Code {
	if w.Shifts[id] != nil {
		return decision.Duplicate
	}
	if day < today || day > 365000 || capacity < 1 || capacity > 1000000 {
		return decision.Invalid
	}
	for _, s := range w.Shifts {
		if s.Technician == tech && s.Day == day {
			return decision.Duplicate
		}
	}
	w.Shifts[id] = &Shift{Site: site, Technician: tech, Day: day, Capacity: capacity, Remaining: capacity}
	return decision.OK
}

func (w Workshop) Schedule(id, visit string, today int, change bool) decision.Code {
	t := w.Tickets[id]
	if change {
		if d := t.Require("scheduled"); d != decision.OK {
			return d
		}
		for _, p := range t.Lines {
			if p.Status == "held" || p.Status == "installed" {
				return decision.Conflict
			}
		}
		if visit == t.Visit {
			return decision.Invalid
		}
	} else if d := t.Require("accepted"); d != decision.OK {
		return d
	}
	s := w.Shifts[visit]
	if s == nil {
		return decision.Missing
	}
	if s.Site != t.Site {
		return "mismatch"
	}
	if s.Technician == t.Owner {
		return decision.Forbidden
	}
	if s.Day < today {
		return "late"
	}
	if s.Remaining == 0 {
		return "capacity"
	}
	if change {
		w.Shifts[t.Visit].Remaining++
	}
	s.Remaining--
	t.Visit, t.Status = visit, "scheduled"
	return decision.OK
}

func (s *Shift) admit(actor string, today int) decision.Code {
	if s.Technician != actor {
		return decision.Forbidden
	}
	if today < s.Day {
		return "early"
	}
	return decision.OK
}
func (w Workshop) Complete(id, actor string, today int) decision.Code {
	t := w.Tickets[id]
	if d := t.Require("scheduled"); d != decision.OK {
		return d
	}
	if d := w.Shifts[t.Visit].admit(actor, today); d != decision.OK {
		return d
	}
	for _, p := range t.Lines {
		if p.Status != "withdrawn" && p.Status != "installed" {
			return "parts"
		}
	}
	t.Status = "repaired"
	return decision.OK
}
