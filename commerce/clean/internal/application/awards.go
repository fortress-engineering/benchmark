package application

import "network/internal/domain"

func (s *Supply) bid(c SupplyCommand) domain.Fault {
	if s.Quotes[c.ID] != nil {
		return duplicate
	}
	t := s.Tenders[c.Ref]
	if t == nil {
		return missing
	}
	if t.Status != "bidding" {
		return domain.Conflict
	}
	a := s.Agreements[c.Key]
	if a == nil {
		return missing
	}
	q := &domain.Quote{ID: c.ID, Tender: c.Ref, Agreement: c.Key, Price: c.Amount, Arrival: c.Day}
	if f := t.PriceBid(q, s.Plans[t.Plan].SKU, *a, *s.Vendors[a.Supplier], s.Today); f != "" {
		return f
	}
	for _, other := range s.Quotes {
		if other.Tender == q.Tender && other.Vendor == q.Vendor {
			return duplicate
		}
	}
	s.Quotes[c.ID] = q
	return ""
}

// Re-evaluate eligibility at each read and again at award. A previous
// ranking cannot reserve credit or protect a bid from expiration.
func (s *Supply) rank(id string) (*domain.Quote, domain.Fault) {
	t := s.Tenders[id]
	if t == nil {
		return nil, missing
	}
	if t.Status != "bidding" {
		return nil, domain.Conflict
	}
	balances := s.aging()
	var best *domain.Quote
	for _, q := range s.Quotes {
		if q.Tender != id || !s.Agreements[q.Agreement].Current(s.Today) {
			continue
		}
		if s.Vendors[q.Vendor].CanCommit(q.Gross, balances[q.Vendor].Arrears()) && q.PreferredTo(best) {
			best = q
		}
	}
	if best == nil {
		return nil, "empty"
	}
	return best, ""
}

func (s *Supply) award(c Command) domain.Fault {
	if s.Purchases[c.ID] != nil {
		return duplicate
	}
	t := s.Tenders[c.Ref]
	if t == nil {
		return missing
	}
	if f := t.CanAward(c.Actor, s.Today); f != "" {
		return f
	}
	q, f := s.rank(c.Ref)
	if f != "" {
		return f
	}
	s.Purchases[c.ID] = t.Award(*q, s.Vendors[q.Vendor], *s.Plans[t.Plan], c.Actor)
	return ""
}
