package main

import "network/wire"

type promotion struct {
	SKU, Currency                      string
	Allowance, Rate, Remaining, Expiry int
}

func (s *salesState) handlePromotion(c wire.Command) wire.Result {
	p := s.Promotions[c.ID]
	if c.Op == "pool" {
		if p == nil {
			return result("missing")
		}
		return row(c.ID, p.SKU, p.Currency, p.Allowance, p.Rate, p.Remaining, p.Expiry)
	}
	if p != nil {
		return result("duplicate")
	}
	if c.Amount <= 0 || c.Tax <= 0 || c.Tax >= 10000 || c.Day < s.Today {
		return result("invalid")
	}
	s.Promotions[c.ID] = &promotion{
		SKU: c.SKU, Currency: c.Kind, Allowance: c.Amount, Rate: c.Tax, Remaining: c.Amount, Expiry: c.Day,
	}
	return result("ok")
}

func (p *promotion) covers(o *offer, currency string) bool {
	return p.Currency == currency && p.SKU == o.SKU && p.Expiry >= o.Expiry
}

func (p *promotion) discount(list int) int {
	return min(p.Remaining, roundedShare(list, p.Rate, 10000))
}
