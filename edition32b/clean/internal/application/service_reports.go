package application

import "network/internal/domain"

func (s *Service) snapshot(id, site string) domain.Fault {
	if s.Reports[id] != nil {
		return duplicate
	}
	r := &domain.ServiceReport{Day: s.Today}
	for _, t := range s.Tickets {
		if t.Site == site && t.Agreed != nil {
			r.Include(*t.Invoice(s.Claims[t.Claim]))
		}
	}
	s.Reports[id] = r
	return ""
}

func (s *Service) queryService(c Command) Result {
	id := c.ID
	switch c.Op {
	case "device":
		return read(id, s.Devices[id])
	case "bulletin":
		return read(id, s.Recalls[id])
	case "case":
		return read(id, s.Tickets[id])
	case "capacity":
		return read(id, s.Shifts[id])
	case "component":
		return read(id, s.Parts[id])
	case "claim":
		return read(id, s.Claims[id])
	case "report":
		return read(id, s.Reports[id])
	case "estimate", "invoice":
		t := s.Tickets[id]
		if t == nil {
			return outcome(missing)
		}
		if c.Op == "estimate" {
			e, f := s.estimate(t)
			if f != "" {
				return outcome(f)
			}
			return read(id, e)
		}
		v := t.Invoice(s.Claims[t.Claim])
		if v == nil {
			return outcome(domain.Conflict)
		}
		return read(id, v)
	default:
		return outcome(unknown)
	}
}
