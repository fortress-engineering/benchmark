package application

import "network/internal/domain"

func (s *Service) collectRepair(c Command) domain.Fault {
	if s.Payments[c.ID] != nil {
		return duplicate
	}
	t := s.Tickets[c.Ref]
	if t == nil {
		return missing
	}
	p := &domain.RepairPayment{Ticket: c.Ref, Actor: c.Actor, Amount: c.Amount}
	if f := t.Collect(*p, s.Shifts[t.Visit]); f != "" {
		return f
	}
	s.Payments[c.ID] = p
	return ""
}

func (s *Service) delivery(c Command, carrier Shipping) domain.Fault {
	t := s.Tickets[c.ID]
	if t == nil {
		return missing
	}
	if t.Status == "closed" {
		return ""
	}
	if c.Op == "release" {
		if t.Status == "outbound" {
			return ""
		}
		if f := t.CanRelease(); f != "" {
			return f
		}
		if f := carrier.Book(c.ID, t.Device, t.Site, 1); f != "" {
			return f
		}
		t.Status = "outbound"
		return ""
	}
	if t.Status != "outbound" {
		return domain.Conflict
	}
	if f := carrier.Track(c.ID); f != "" {
		return f
	}
	t.Status, t.ClosedDay = "closed", s.Today
	s.Devices[t.Device].OpenTicket = ""
	return ""
}

func (s *Service) claim(c Command) domain.Fault {
	claim := s.Claims[c.ID]
	if c.Op == "file" {
		if claim != nil {
			return duplicate
		}
		t := s.Tickets[c.Ref]
		if t == nil {
			return missing
		}
		filed, f := t.File(c.ID, c.Ref, c.Actor, s.Today, s.Shifts[t.Visit])
		if f == "" {
			s.Claims[c.ID] = filed
		}
		return f
	}
	if claim == nil {
		return missing
	}
	switch c.Op {
	case "assess":
		return claim.Assess(c.Actor, c.Amount)
	case "decide":
		return claim.Decide(c.Actor, c.Amount)
	default:
		return claim.Respond(c.Actor, c.Op == "appeal")
	}
}
