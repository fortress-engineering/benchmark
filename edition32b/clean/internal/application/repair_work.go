package application

import "network/internal/domain"

func (s *Service) bench(c Command) domain.Fault {
	if s.Shifts[c.ID] != nil {
		return duplicate
	}
	shift := &domain.Shift{Site: c.Site, Technician: c.Actor, Day: c.Day, Capacity: c.Units, Remaining: c.Units}
	if !shift.Valid(s.Today) {
		return domain.Invalid
	}
	for _, prior := range s.Shifts {
		if prior.Day == c.Day && prior.Technician == c.Actor {
			return duplicate
		}
	}
	s.Shifts[c.ID] = shift
	return ""
}

func (s *Service) visit(c Command) domain.Fault {
	t := s.Tickets[c.ID]
	if t == nil {
		return missing
	}
	current := s.Shifts[t.Visit]
	if c.Op == "complete" {
		if f := t.Complete(c.Actor, s.Today, current, s.Parts); f != "" {
			return f
		}
		s.Devices[t.Device].RecordRepair(*t, s.Recalls[t.Recall])
		return ""
	}
	if f := t.CanSchedule(c.Op == "reschedule", c.Ref, s.Parts); f != "" {
		return f
	}
	next := s.Shifts[c.Ref]
	if next == nil {
		return missing
	}
	return t.Schedule(c.Ref, next, current, s.Today)
}

// A protected reservation belongs to this line for its entire lifetime.
// Duplicate reserve and terminal dispatch therefore acknowledge lost replies.
func (s *Service) component(c Command, stock ComponentStock) domain.Fault {
	p := s.Parts[c.ID]
	if p == nil {
		return missing
	}
	t := s.Tickets[p.Ticket]
	if c.Op == "reserve" {
		if p.Status == "held" {
			return ""
		}
		if p.Status != "quoted" || t.Status != "scheduled" {
			return domain.Conflict
		}
		if f := stock.Reserve(c.ID, t.Site, p.SKU, p.Units); f != "" && f != duplicate {
			return f
		}
		p.Status = "held"
		return ""
	}
	if p.Status == "installed" {
		return ""
	}
	if p.Status != "held" {
		return domain.Conflict
	}
	if f := s.Shifts[t.Visit].CheckWork(c.Actor, s.Today); f != "" {
		return f
	}
	if f := stock.Dispatch(c.ID); f != "" && f != domain.Conflict {
		return f
	}
	p.Status = "installed"
	return ""
}
