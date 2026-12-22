package application

import "network/internal/domain"

func (s *Service) coverage(c Command) domain.Fault {
	switch c.Op {
	case "policy":
		if s.Policies[c.ID] != nil {
			return duplicate
		}
		p := &domain.Policy{SKU: c.SKU, Limit: c.Amount, MaxClaims: c.Units, Term: c.Day, Deductible: c.Tax}
		if !p.Valid() {
			return domain.Invalid
		}
		s.Policies[c.ID] = p
	case "retire":
		p := s.Policies[c.ID]
		if p == nil {
			return missing
		}
		if p.Retired {
			return domain.Conflict
		}
		p.Retired = true
	case "recall":
		if s.Recalls[c.ID] != nil {
			return duplicate
		}
		if c.Day < s.Today || c.Day > domain.LastServiceDay {
			return domain.Invalid
		}
		s.Recalls[c.ID] = &domain.Bulletin{SKU: c.SKU, Site: c.Site, End: c.Day, Status: "active"}
	case "lift":
		b := s.Recalls[c.ID]
		if b == nil {
			return missing
		}
		if b.Status != "active" {
			return domain.Conflict
		}
		b.Status = "lifted"
	}
	return ""
}

// Retired serials continue to count against their original order.
func (s *Service) enrolled(order string) int {
	n := 0
	for _, d := range s.Devices {
		if d.Order == order {
			n++
		}
	}
	return n
}

func (s *Service) enroll(c ServiceCommand, orders Entitlements) domain.Fault {
	if s.Devices[c.ID] != nil {
		return duplicate
	}
	p := s.Policies[c.Key]
	if p == nil {
		return missing
	}
	if p.Retired {
		return domain.Conflict
	}
	sku, remaining, f := orders.Entitlement(c.Ref)
	if f != "" {
		return f
	}
	if sku != p.SKU {
		return "mismatch"
	}
	if s.enrolled(c.Ref) >= remaining {
		return domain.Shortage
	}
	s.Devices[c.ID] = p.Activate(c.Ref, c.Key, c.Actor, s.Today)
	return ""
}

func (s *Service) intake(c ServiceCommand, orders Entitlements) domain.Fault {
	if s.Tickets[c.ID] != nil {
		return duplicate
	}
	d := s.Devices[c.Ref]
	if d == nil {
		return missing
	}
	if f := d.CheckOwner(c.Actor); f != "" {
		return f
	}
	if d.OpenTicket != "" {
		return "busy"
	}
	p := s.Policies[d.Policy]
	if c.Key != "" {
		b := s.Recalls[c.Key]
		if b == nil {
			return missing
		}
		if f := b.Eligible(s.Today, p.SKU, c.Site, d.Applied[c.Key]); f != "" {
			return f
		}
	}
	_, remaining, f := orders.Entitlement(d.Order)
	if f != "" {
		return f
	}
	if remaining < s.enrolled(d.Order) {
		return "review"
	}
	s.Tickets[c.ID] = d.Open(c.ID, c.Ref, c.Site, c.Key, s.Today, *p)
	return ""
}
