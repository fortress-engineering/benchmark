package main

import "network/wire"

type quote struct {
	ID, Tender, Vendor, Agreement string
	Price, Gross, Tax, Arrival    int
}

func (s *supplyState) bid(c wire.Command) wire.Result {
	if s.Quotes[c.ID] != nil {
		return result("duplicate")
	}
	t := s.Tenders[c.Ref]
	if t == nil {
		return result("missing")
	}
	if t.Status != "bidding" {
		return result("conflict")
	}
	a := s.Agreements[c.Key]
	if a == nil {
		return result("missing")
	}
	if a.SKU != s.Plans[t.Plan].SKU {
		return result("mismatch")
	}
	if !a.validOn(s.Today) {
		return result("expired")
	}
	if s.Vendors[a.Vendor].Status != "active" {
		return result("suspended")
	}
	if s.Today > t.Deadline {
		return result("late")
	}
	if t.Units%a.Lot != 0 || c.Amount < 1 || c.Amount > a.Price || c.Day <= t.Deadline {
		return result("invalid")
	}
	for _, q := range s.Quotes {
		if q.Tender == c.Ref && q.Vendor == a.Vendor {
			return result("duplicate")
		}
	}
	net := c.Amount * t.Units
	tax := (net*a.Rate + 5000) / 10000
	s.Quotes[c.ID] = &quote{
		ID: c.ID, Tender: c.Ref, Vendor: a.Vendor, Agreement: c.Key,
		Price: c.Amount, Gross: net + tax, Tax: tax, Arrival: c.Day,
	}
	return result("ok")
}

func (q *quote) beats(other *quote) bool {
	if q.Gross != other.Gross {
		return q.Gross < other.Gross
	}
	if q.Arrival != other.Arrival {
		return q.Arrival < other.Arrival
	}
	return q.ID < other.ID
}

// Rank and award both re-evaluate eligibility as of the decision day.
func (s *supplyState) bestQuote(tenderID string) *quote {
	aging := s.aging()
	var best *quote
	for _, q := range s.Quotes {
		if q.Tender != tenderID || !s.Agreements[q.Agreement].validOn(s.Today) {
			continue
		}
		v := s.Vendors[q.Vendor]
		if v.Status != "active" || q.Gross > v.Limit-v.Exposure || aging[q.Vendor].arrears() != 0 {
			continue
		}
		if best == nil || q.beats(best) {
			best = q
		}
	}
	return best
}
