package main

import "network/wire"

type offer struct {
	Buyer, SKU, Site, Tariff, Deal, Promo, RateID, Status string
	Units, List, Discount, Tax, Gross, Base, Expiry       int
}

func (s *salesState) quote(c wire.Command) wire.Result {
	if s.Offers[c.ID] != nil {
		return result("duplicate")
	}
	b := s.Buyers[c.Ref]
	if b == nil {
		return result("missing")
	}
	if b.Status != "active" {
		return result("blocked")
	}
	if !validQuantity(c.Units) || c.Tax < 0 || c.Tax > 10000 || c.Day < s.Today {
		return result("invalid")
	}
	o := &offer{Buyer: c.Ref, SKU: c.SKU, Site: c.Site, Units: c.Units, Expiry: c.Day, Promo: c.Key, RateID: s.Current[b.Currency], Status: "open"}
	if o.RateID == "" || !s.price(o, b.Currency) {
		return result("unpriced")
	}
	if o.Promo != "" {
		p := s.Promotions[o.Promo]
		if p == nil {
			return result("missing")
		}
		if !p.covers(o, b.Currency) {
			return result("mismatch")
		}
		o.Discount = p.discount(o.List)
	}
	net := o.List - o.Discount
	o.Tax = roundedShare(net, c.Tax, 10000)
	o.Gross = net + o.Tax
	o.Base = s.Rates[o.RateID].convert(o.Gross)
	if o.Gross == 0 || o.Base == 0 {
		return result("dust")
	}
	s.Offers[c.ID] = o
	return result("ok")
}

func (s *salesState) handleOffer(c wire.Command) wire.Result {
	o := s.Offers[c.ID]
	if o == nil {
		return result("missing")
	}
	if c.Op == "abandon" {
		if o.Status != "open" {
			return result("conflict")
		}
		o.Status = "withdrawn"
		return result("ok")
	}
	fields := []any{o.Buyer, o.SKU, o.Site, o.Units, o.Tariff, o.Deal, o.Promo, o.List, o.Discount, o.Tax, o.Gross}
	if c.Version != 1 {
		fields = append(fields, o.RateID, o.Base, o.Expiry, o.Status)
	}
	return row(c.ID, fields...)
}
