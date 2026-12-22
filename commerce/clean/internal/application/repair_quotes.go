package application

import "network/internal/domain"

func (s *Service) estimate(t *domain.Ticket) (*domain.Estimate, domain.Fault) {
	d := s.Devices[t.Device]
	return t.Estimate(s.Parts, d.Remaining, s.Policies[d.Policy].Deductible)
}

func (s *Service) quotation(c Command) domain.Fault {
	switch c.Op {
	case "part":
		if s.Parts[c.ID] != nil {
			return duplicate
		}
		t := s.Tickets[c.Ref]
		if t == nil {
			return missing
		}
		p := &domain.Component{Ticket: c.Ref, SKU: c.SKU, Units: c.Units, Price: c.Amount}
		if f := t.Quote(c.ID, p); f != "" {
			return f
		}
		s.Parts[c.ID] = p
		return ""
	case "remove":
		p := s.Parts[c.ID]
		if p == nil {
			return missing
		}
		return p.Withdraw(*s.Tickets[p.Ticket])
	}
	t := s.Tickets[c.ID]
	if t == nil {
		return missing
	}
	switch c.Op {
	case "cancel":
		return t.Cancel(c.Actor, s.Devices[t.Device])
	case "diagnose":
		return t.Diagnose(c.Kind, c.Actor, c.Amount)
	default:
		e, f := s.estimate(t)
		if f != "" {
			return f
		}
		return t.Consent(c.Actor, c.Amount, e)
	}
}
