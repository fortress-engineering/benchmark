package application

import "network/internal/domain"

func (s *Supply) catalog(c Command) domain.Fault {
	vendor := s.Vendors[c.ID]
	switch c.Op {
	case "supplier":
		if vendor != nil {
			return duplicate
		}
		v, f := domain.NewSupplier(c.Kind, c.Amount, c.Day)
		if f == "" {
			s.Vendors[c.ID] = v
		}
		return f
	case "terms":
		if s.Agreements[c.ID] != nil {
			return duplicate
		}
		owner := s.Vendors[c.Ref]
		if owner == nil {
			return missing
		}
		a := &domain.Agreement{Supplier: c.Ref, SKU: c.SKU, Price: c.Amount, Lot: c.Units, Rate: c.Tax, Expiry: c.Day}
		if f := owner.Offer(a, s.Today); f != "" {
			return f
		}
		s.Agreements[c.ID] = a
		return ""
	case "rescind":
		a := s.Agreements[c.ID]
		if a == nil {
			return missing
		}
		return a.Rescind()
	}
	if vendor == nil {
		return missing
	}
	if c.Op == "revise" {
		return vendor.Revise(c.Amount, c.Day)
	}
	return vendor.SetSuspended(c.Op == "suspend")
}
