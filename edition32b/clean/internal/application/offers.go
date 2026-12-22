package application

import "network/internal/domain"

func (s *Sales) quote(c SalesCommand) domain.Fault {
	if s.Offers[c.ID] != nil {
		return duplicate
	}
	b := s.Buyers[c.Ref]
	if b == nil {
		return missing
	}
	if b.Status == "blocked" {
		return "blocked"
	}
	o := &domain.Offer{Buyer: c.Ref, SKU: c.SKU, Site: c.Site, Units: c.Units, Expiry: c.Day, Promo: c.Key, RateID: s.Current[b.Currency]}
	if !o.Valid(s.Today, c.Tax) {
		return domain.Invalid
	}
	if o.RateID == "" {
		return "unpriced"
	}
	if f := o.SelectPrice(b.Currency, s.Tariffs, s.Deals); f != "" {
		return f
	}
	promo := s.Promotions[o.Promo]
	if o.Promo != "" && promo == nil {
		return missing
	}
	if f := o.Freeze(s.Rates[o.RateID], c.Tax, promo); f != "" {
		return f
	}
	s.Offers[c.ID] = o
	return ""
}

func (s *Sales) resources(o *domain.Offer) domain.Commitment {
	return domain.Commitment{Offer: o, Buyer: s.Buyers[o.Buyer], Deal: s.Deals[o.Deal], Promo: s.Promotions[o.Promo]}
}

func (s *Sales) commit(c Command) domain.Fault {
	if s.Sales[c.ID] != nil {
		return duplicate
	}
	o := s.Offers[c.Ref]
	if o == nil {
		return missing
	}
	if f := s.resources(o).Confirm(s.Today, s.aging(o.Buyer).PastDue()); f != "" {
		return f
	}
	s.Sales[c.ID] = &domain.Sale{Offer: c.Ref, Actor: c.Actor, Status: "committed"}
	return ""
}
