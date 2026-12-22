package application

import "network/internal/domain"

func (s *Sales) billing(c Command) domain.Fault {
	if c.Op == "deposit" {
		if s.Deposits[c.ID] != nil {
			return duplicate
		}
		if s.Buyers[c.Ref] == nil {
			return missing
		}
		if c.Amount <= 0 {
			return domain.Invalid
		}
		s.Deposits[c.ID] = &domain.Deposit{Buyer: c.Ref, Cashier: c.Actor, Amount: c.Amount, Unapplied: c.Amount}
		return ""
	}
	if s.Invoices[c.ID] != nil {
		return duplicate
	}
	sale := s.Sales[c.Ref]
	if sale == nil {
		return missing
	}
	o := s.Offers[sale.Offer]
	invoice, f := sale.Bill(c.ID, c.Ref, c.Actor, s.Today, s.Buyers[o.Buyer].Terms, *o)
	if f != "" {
		return f
	}
	s.Invoices[c.ID] = invoice
	return ""
}

func (s *Sales) apply(c SalesCommand) domain.Fault {
	if s.Allocations[c.ID] != nil {
		return duplicate
	}
	i := s.Invoices[c.Ref]
	if i == nil {
		return missing
	}
	if i.Status != "open" {
		return domain.Conflict
	}
	payment := s.Deposits[c.Key]
	if payment == nil {
		return missing
	}
	b := s.Buyers[i.Buyer]
	a := &domain.Allocation{Invoice: c.Ref, Receipt: c.Key, Foreign: c.Units, Actor: c.Actor, RateID: s.Current[b.Currency]}
	if f := i.Apply(a, payment, b, s.Rates[a.RateID]); f != "" {
		return f
	}
	s.Allocations[c.ID] = a
	return ""
}

func (s *Sales) collectDebt(c Command) domain.Fault {
	existing := s.Cases[c.ID]
	if c.Op == "review" {
		if existing == nil {
			return missing
		}
		i := s.Invoices[existing.Invoice]
		return existing.Review(s.Today, *i, s.Buyers[i.Buyer])
	}
	if existing != nil {
		return duplicate
	}
	i := s.Invoices[c.Ref]
	if i == nil {
		return missing
	}
	promise, f := i.Chase(c.Ref, c.Actor, s.Today, c.Day)
	if f != "" {
		return f
	}
	for _, prior := range s.Cases {
		if prior.Invoice == c.Ref && prior.Status == "promised" {
			return duplicate
		}
	}
	s.Cases[c.ID] = promise
	return ""
}
