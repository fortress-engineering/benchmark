package subscription

import "network/wire"

type deposit struct {
	Owner           string
	Amount, Applied int
}

type payment struct {
	Invoice, Deposit string
	Amount           int
}

func (s *state) wallet(c wire.Command) wire.Result {
	switch c.Op {
	case "deposit":
		if s.Deposits[c.ID] != nil {
			return result("duplicate")
		}
		if c.Amount < 1 || c.Amount > 200_000_000_000 {
			return result("invalid")
		}
		s.Deposits[c.ID] = &deposit{Owner: c.Actor, Amount: c.Amount}
	case "pay":
		if _, ok := s.Payments[c.ID]; ok {
			return result("duplicate")
		}
		i := s.Invoices[c.Ref]
		if i == nil {
			return result("missing")
		}
		if i.status() != "open" {
			return result("conflict")
		}
		d := s.Deposits[c.Key]
		if d == nil {
			return result("missing")
		}
		if d.Owner != i.Owner {
			return result("mismatch")
		}
		if c.Amount < 1 || c.Amount > i.balance() {
			return result("invalid")
		}
		if c.Amount > d.Amount-d.Applied {
			return result("funds")
		}
		s.Payments[c.ID] = payment{Invoice: c.Ref, Deposit: c.Key, Amount: c.Amount}
		d.Applied += c.Amount
		i.Paid += c.Amount
	case "wallet":
		var deposited, applied, owed, overdue int
		for _, d := range s.Deposits {
			if d.Owner == c.Actor {
				deposited += d.Amount
				applied += d.Applied
			}
		}
		for _, i := range s.Invoices {
			if i.Owner == c.Actor {
				owed += i.balance()
				if s.Today > i.Due {
					overdue += i.balance()
				}
			}
		}
		return row(c.Actor, deposited, applied, deposited-applied, owed, overdue)
	}
	return result("ok")
}

type dispute struct {
	Invoice, Owner, Resolver string
	Requested, Credit        int
}

func (s *state) review(c wire.Command) wire.Result {
	d := s.Disputes[c.ID]
	if c.Op == "dispute" {
		if d != nil {
			return result("duplicate")
		}
		i := s.Invoices[c.Ref]
		if i == nil {
			return result("missing")
		}
		if i.status() != "open" {
			return result("conflict")
		}
		if i.Owner != c.Actor {
			return result("forbidden")
		}
		if s.Today > i.Due {
			return result("late")
		}
		if i.DisputeStatus != "" {
			return result("duplicate")
		}
		if c.Amount < 1 || c.Amount > i.balance() {
			return result("invalid")
		}
		s.Disputes[c.ID] = &dispute{Invoice: c.Ref, Owner: c.Actor, Requested: c.Amount}
		i.DisputeStatus = "pending"
		return result("ok")
	}
	if d == nil {
		return result("missing")
	}
	if c.Op == "decision" {
		return row(c.ID, d.Invoice, d.Owner, d.Requested, s.Invoices[d.Invoice].DisputeStatus, d.Credit, d.Resolver)
	}
	if d.Resolver != "" {
		return result("conflict")
	}
	if d.Owner == c.Actor {
		return result("forbidden")
	}
	if c.Amount < 0 || c.Amount > d.Requested {
		return result("invalid")
	}
	d.Resolver = c.Actor
	d.Credit = c.Amount
	i := s.Invoices[d.Invoice]
	i.Credit = c.Amount
	i.DisputeStatus = "resolved"
	return result("ok")
}
