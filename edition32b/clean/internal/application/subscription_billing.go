package application

import "network/internal/domain"

func (s *Subscriptions) event(c Command) domain.Fault {
	if r := s.Events[c.ID]; r != nil {
		if r.Contract == c.Ref && r.Day == c.Day && r.Original == c.Units {
			return ""
		}
		return domain.Conflict
	}
	sub := s.Contracts[c.Ref]
	if sub == nil {
		return missing
	}
	r, f := sub.Record(*s.Plans[sub.Plan], c.Ref, s.Today, c.Day, c.Units)
	if f != "" {
		return f
	}
	s.Events[c.ID] = r
	return ""
}

func (s *Subscriptions) adjust(c Command) domain.Fault {
	if _, ok := s.Adjustments[c.ID]; ok {
		return duplicate
	}
	r := s.Events[c.Ref]
	if r == nil {
		return missing
	}
	sub := s.Contracts[r.Contract]
	change := domain.MeterCorrection{Event: c.Ref, Actor: c.Actor, Units: c.Units}
	if f := sub.Correct(*s.Plans[sub.Plan], r, change); f != "" {
		return f
	}
	s.Adjustments[c.ID] = change
	return ""
}

func (s *Subscriptions) bill(id, ref string) domain.Fault {
	if s.Invoices[id] != nil {
		return duplicate
	}
	sub := s.Contracts[ref]
	if sub == nil {
		return missing
	}
	i, f := sub.Bill(*s.Plans[sub.Plan], id, ref, s.Today)
	if f != "" {
		return f
	}
	s.Invoices[id] = i
	return ""
}

func (s *Subscriptions) settle(c SubscriptionCommand) domain.Fault {
	switch c.Op {
	case "deposit":
		if s.Deposits[c.ID] != nil {
			return duplicate
		}
		if c.Amount < 1 || c.Amount > 200_000_000_000 {
			return domain.Invalid
		}
		s.Deposits[c.ID] = &domain.WalletDeposit{Owner: c.Actor, Amount: c.Amount}
	case "pay":
		if _, ok := s.Payments[c.ID]; ok {
			return duplicate
		}
		i := s.Invoices[c.Ref]
		if i == nil {
			return missing
		}
		if i.Status != "open" {
			return domain.Conflict
		}
		d := s.Deposits[c.Key]
		if d == nil {
			return missing
		}
		if f := i.Pay(d, c.Amount); f != "" {
			return f
		}
		s.Payments[c.ID] = domain.WalletPayment{Invoice: c.Ref, Deposit: c.Key, Amount: c.Amount}
	case "dispute":
		if s.Disputes[c.ID] != nil {
			return duplicate
		}
		i := s.Invoices[c.Ref]
		if i == nil {
			return missing
		}
		d, f := i.Contest(c.ID, c.Ref, c.Actor, s.Today, c.Amount)
		if f != "" {
			return f
		}
		s.Disputes[c.ID] = d
	case "resolve":
		d := s.Disputes[c.ID]
		if d == nil {
			return missing
		}
		return d.Resolve(s.Invoices[d.Invoice], c.Actor, c.Amount)
	}
	return ""
}

func (s *Subscriptions) export(id string, merchant ReceiptFunding) domain.Fault {
	i := s.Invoices[id]
	if i == nil {
		return missing
	}
	if i.Status != "settled" {
		return domain.Conflict
	}
	if i.Exported {
		return ""
	}
	if net := i.Price.Total() - i.Credit; net > 0 {
		// The protected invoice reference makes a duplicate proof of prior funding.
		if f := merchant.FundReceipt(id, net); f != "" && f != duplicate {
			return f
		}
	}
	i.Exported = true
	return ""
}
