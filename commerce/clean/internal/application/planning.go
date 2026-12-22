package application

import "network/internal/domain"

func (s *Supply) planning(c Command, inventory Inventory) domain.Fault {
	switch c.Op {
	case "plan":
		if s.Plans[c.ID] != nil {
			return duplicate
		}
		plan := &domain.Plan{Site: c.Site, SKU: c.SKU, Safety: c.Units, Target: c.Amount}
		if !plan.Valid() {
			return domain.Invalid
		}
		for _, other := range s.Plans {
			if other.Site == c.Site && other.SKU == c.SKU {
				return duplicate
			}
		}
		s.Plans[c.ID] = plan
		return ""
	case "survey":
		plan := s.Plans[c.ID]
		if plan == nil {
			return missing
		}
		v, f := inventory.Observe(plan.Site, plan.SKU)
		if f != "" {
			return f
		}
		return plan.Survey(v.Free, v.Capacity, s.Today, v.Frozen)
	default:
		if s.Tenders[c.ID] != nil {
			return duplicate
		}
		plan := s.Plans[c.Ref]
		if plan == nil {
			return missing
		}
		t, f := plan.Solicit(c.Ref, c.Actor, c.Units, c.Day, s.Today)
		if f == "" {
			s.Tenders[c.ID] = t
		}
		return f
	}
}
