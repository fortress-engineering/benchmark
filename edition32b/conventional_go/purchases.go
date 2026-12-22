package main

import "network/wire"

type purchase struct {
	Vendor, Quote, Awarder, Site, SKU       string
	Units, Days, Price, Gross, Tax, Arrival int
	Status                                  string
	Planned, Received, Invoiced, Paid       int
}

func (s *supplyState) award(c wire.Command) wire.Result {
	if s.Purchases[c.ID] != nil {
		return result("duplicate")
	}
	t := s.Tenders[c.Ref]
	if t == nil {
		return result("missing")
	}
	if t.Status != "bidding" {
		return result("conflict")
	}
	if s.Today <= t.Deadline {
		return result("early")
	}
	if c.Actor == t.Actor {
		return result("forbidden")
	}
	q := s.bestQuote(c.Ref)
	if q == nil {
		return result("empty")
	}
	v, plan := s.Vendors[q.Vendor], s.Plans[t.Plan]
	s.Purchases[c.ID] = &purchase{
		Vendor: q.Vendor, Quote: q.ID, Awarder: c.Actor, Site: plan.Site, SKU: plan.SKU,
		Units: t.Units, Days: v.Days, Price: q.Price, Gross: q.Gross, Tax: q.Tax,
		Arrival: q.Arrival, Status: "ordered",
	}
	t.Status, t.WinningQuote = "awarded", q.ID
	v.Exposure += q.Gross
	return result("ok")
}

func (s *supplyState) handlePurchase(c wire.Command) wire.Result {
	p := s.Purchases[c.ID]
	if p == nil {
		return result("missing")
	}
	if c.Op == "purchase" {
		return row(c.ID, p.Vendor, p.Quote, p.Units, p.Gross, p.Tax, p.Arrival,
			p.Status, p.Planned, p.Received, p.Invoiced, p.Paid)
	}
	if p.Status != "ordered" || p.Planned != 0 {
		return result("conflict")
	}
	if c.Actor != p.Awarder {
		return result("forbidden")
	}
	p.Status = "terminated"
	s.Vendors[p.Vendor].Exposure -= p.Gross
	return result("ok")
}
