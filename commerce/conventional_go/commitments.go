package main

import "network/wire"

type sale struct {
	Offer, Actor, Status, Picker, Invoice string
	ShippedDay, DeliveredDay              int
}

func (s *salesState) confirmSale(c wire.Command) wire.Result {
	if s.Sales[c.ID] != nil {
		return result("duplicate")
	}
	o := s.Offers[c.Ref]
	if o == nil {
		return result("missing")
	}
	if o.Status != "open" {
		return result("conflict")
	}
	if s.Today > o.Expiry {
		return result("expired")
	}
	b := s.Buyers[o.Buyer]
	if b.Status != "active" {
		return result("blocked")
	}
	if s.age(o.Buyer).pastDue() > 0 {
		return result("overdue")
	}
	d := s.Deals[o.Deal]
	if d != nil && d.Available < o.Units {
		return result("quota")
	}
	p := s.Promotions[o.Promo]
	if p != nil && p.Remaining < o.Discount {
		return result("budget")
	}
	if b.Limit-b.Exposure < o.Base {
		return result("credit")
	}

	if d != nil {
		d.Available -= o.Units
	}
	if p != nil {
		p.Remaining -= o.Discount
	}
	b.Exposure += o.Base
	o.Status = "won"
	s.Sales[c.ID] = &sale{Offer: c.Ref, Actor: c.Actor, Status: "committed"}
	return result("ok")
}

func (s *salesState) releaseCommitment(o *offer) {
	if d := s.Deals[o.Deal]; d != nil {
		d.Available += o.Units
	}
	if p := s.Promotions[o.Promo]; p != nil {
		p.Remaining += o.Discount
	}
	s.Buyers[o.Buyer].Exposure -= o.Base
}
