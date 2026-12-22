package main

import "network/wire"

type shift struct {
	Site, Technician         string
	Day, Capacity, Remaining int
}

func (s *serviceState) bench(c wire.Command) wire.Result {
	b := s.Shifts[c.ID]
	if c.Op == "capacity" {
		if b == nil {
			return result("missing")
		}
		return row(c.ID, b.Site, b.Day, b.Technician, b.Capacity, b.Remaining)
	}
	if b != nil {
		return result("duplicate")
	}
	if c.Day < s.Today || c.Day > lastServiceDay || c.Units < 1 || c.Units > 1_000_000 {
		return result("invalid")
	}
	for _, other := range s.Shifts {
		if other.Day == c.Day && other.Technician == c.Actor {
			return result("duplicate")
		}
	}
	s.Shifts[c.ID] = &shift{Site: c.Site, Technician: c.Actor, Day: c.Day, Capacity: c.Units, Remaining: c.Units}
	return result("ok")
}

func (s *serviceState) schedule(c wire.Command) wire.Result {
	t := s.Tickets[c.ID]
	if t == nil {
		return result("missing")
	}
	if c.Op == "reschedule" {
		if t.Status != "scheduled" {
			return result("conflict")
		}
		for _, id := range t.Parts {
			if status := s.Parts[id].Status; status == "held" || status == "installed" {
				return result("conflict")
			}
		}
		if t.Visit == c.Ref {
			return result("invalid")
		}
	} else if t.Status != "accepted" {
		return result("conflict")
	}
	b := s.Shifts[c.Ref]
	if b == nil {
		return result("missing")
	}
	if b.Site != t.Site {
		return result("mismatch")
	}
	if b.Technician == t.Owner {
		return result("forbidden")
	}
	if b.Day < s.Today {
		return result("late")
	}
	if b.Remaining == 0 {
		return result("capacity")
	}
	if t.Visit != "" {
		s.Shifts[t.Visit].Remaining++
	}
	b.Remaining--
	t.Visit, t.Status = c.Ref, "scheduled"
	return result("ok")
}

func (s *serviceState) checkVisit(t *ticket, actor string) string {
	b := s.Shifts[t.Visit]
	if b.Technician != actor {
		return "forbidden"
	}
	if s.Today < b.Day {
		return "early"
	}
	return "ok"
}

func (s *serviceState) complete(c wire.Command) wire.Result {
	t := s.Tickets[c.ID]
	if t == nil {
		return result("missing")
	}
	if t.Status != "scheduled" {
		return result("conflict")
	}
	if code := s.checkVisit(t, c.Actor); code != "ok" {
		return result(code)
	}
	for _, id := range t.Parts {
		if status := s.Parts[id].Status; status != "withdrawn" && status != "installed" {
			return result("parts")
		}
	}
	t.Status = "repaired"
	if t.Recall != "" {
		s.Recalls[t.Recall].Applied[t.Device] = true
	} else {
		d := s.Devices[t.Device]
		d.Claims++
		d.Remaining -= t.Agreed.Benefit
	}
	return result("ok")
}
