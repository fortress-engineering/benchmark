package application

import "network/internal/domain"

func (s *Sales) customer(c Command) domain.Fault {
	b := s.Buyers[c.ID]
	if c.Op == "customer" {
		if b != nil {
			return duplicate
		}
		buyer, f := domain.NewBuyer(c.Kind, c.Amount, c.Day)
		if f != "" {
			return f
		}
		s.Buyers[c.ID] = buyer
		return ""
	}
	if b == nil {
		return missing
	}
	if c.Op == "limit" {
		return b.SetLimit(c.Amount)
	}
	return b.Block(c.Op == "block")
}

func (s *Sales) prices(c Command) domain.Fault {
	switch c.Op {
	case "rate":
		if _, exists := s.Rates[c.ID]; exists {
			return duplicate
		}
		r := domain.ExchangeRate{Currency: c.Kind, Amount: c.Amount}
		if !r.Valid() {
			return domain.Invalid
		}
		s.Rates[c.ID], s.Current[c.Kind] = r, c.ID
	case "tariff":
		if s.Tariffs[c.ID] != nil {
			return duplicate
		}
		t := &domain.Tariff{Currency: c.Kind, SKU: c.SKU, Price: c.Amount, Minimum: c.Units, Expiry: c.Day}
		if !t.Valid(s.Today) {
			return domain.Invalid
		}
		s.Tariffs[c.ID] = t
	case "retire":
		t := s.Tariffs[c.ID]
		if t == nil {
			return missing
		}
		if t.Retired {
			return domain.Conflict
		}
		t.Retired = true
	case "deal":
		if s.Deals[c.ID] != nil {
			return duplicate
		}
		b := s.Buyers[c.Ref]
		if b == nil {
			return missing
		}
		if b.Status == "blocked" {
			return "blocked"
		}
		d := &domain.Deal{Buyer: c.Ref, SKU: c.SKU, Price: c.Amount, Units: c.Units, Available: c.Units, Expiry: c.Day}
		if !d.Valid(s.Today) {
			return domain.Invalid
		}
		s.Deals[c.ID] = d
	case "promotion":
		if s.Promotions[c.ID] != nil {
			return duplicate
		}
		p := &domain.Promotion{Currency: c.Kind, SKU: c.SKU, Allowance: c.Amount, Remaining: c.Amount, Rate: c.Tax, Expiry: c.Day}
		if !p.Valid(s.Today) {
			return domain.Invalid
		}
		s.Promotions[c.ID] = p
	}
	return ""
}
