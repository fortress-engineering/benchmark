package application

import "network/internal/domain"

type BuyerAccount struct {
	domain.Buyer
	PastDue int
}

func (s *Sales) aging(buyer string) domain.TradeAging {
	var a domain.TradeAging
	for _, i := range s.Invoices {
		if i.Buyer == buyer {
			a.Include(*i, s.Today)
		}
	}
	return a
}

func (s *Sales) statement(c Command) domain.Fault {
	if s.Statements[c.ID] != nil {
		return duplicate
	}
	b := s.Buyers[c.Ref]
	if b == nil {
		return missing
	}
	snapshot := &domain.BuyerStatement{
		Buyer: c.Ref, Day: s.Today, Exposure: b.Exposure, PastDue: s.aging(c.Ref).PastDue(), RealizedFX: b.RealizedFX,
	}
	for _, d := range s.Deposits {
		if d.Buyer == c.Ref {
			snapshot.Unapplied += d.Unapplied
		}
	}
	s.Statements[c.ID] = snapshot
	return ""
}

func (s *Sales) querySales(c Command) Result {
	id := c.ID
	switch c.Op {
	case "account", "age":
		b := s.Buyers[id]
		if b == nil {
			return outcome(missing)
		}
		a := s.aging(id)
		if c.Op == "age" {
			return read(id, &a)
		}
		return read(id, &BuyerAccount{Buyer: *b, PastDue: a.PastDue()})
	case "quota":
		return read(id, s.Deals[id])
	case "pool":
		return read(id, s.Promotions[id])
	case "offer":
		return read(id, s.Offers[id])
	case "progress":
		return read(id, s.Sales[id])
	case "receivable":
		return read(id, s.Invoices[id])
	case "receipt":
		return read(id, s.Deposits[id])
	case "allocation":
		return read(id, s.Allocations[id])
	case "collection":
		return read(id, s.Cases[id])
	case "history":
		return read(id, s.Statements[id])
	default:
		return outcome(unknown)
	}
}
