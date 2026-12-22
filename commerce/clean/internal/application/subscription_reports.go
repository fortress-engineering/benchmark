package application

import "network/internal/domain"

type WalletView struct {
	Deposited, Applied, Owed, Overdue int
}

func (s *Subscriptions) wallet(owner string) WalletView {
	var w WalletView
	for _, d := range s.Deposits {
		if d.Owner == owner {
			w.Deposited += d.Amount
			w.Applied += d.Applied
		}
	}
	for _, i := range s.Invoices {
		if i.Owner == owner {
			w.Owed += i.Balance()
			if s.Today > i.Due {
				w.Overdue += i.Balance()
			}
		}
	}
	return w
}

func (s *Subscriptions) sealBook(id, owner string) domain.Fault {
	if s.Reports[id] != nil {
		return duplicate
	}
	r := &domain.SubscriptionReport{Day: s.Today, Owner: owner}
	for _, i := range s.Invoices {
		if i.Owner == owner {
			r.Include(*i)
		}
	}
	s.Reports[id] = r
	return ""
}

func (s *Subscriptions) query(c Command) Result {
	id := c.ID
	switch c.Op {
	case "contract":
		return read(id, s.Contracts[id])
	case "reading":
		return read(id, s.Events[id])
	case "invoice":
		return read(id, s.Invoices[id])
	case "decision":
		return read(id, s.Disputes[id])
	case "report":
		return read(id, s.Reports[id])
	case "wallet":
		return Result{Key: c.Actor, View: s.wallet(c.Actor)}
	case "price", "estimate":
		plan, units := s.Plans[id], c.Units
		if c.Op == "estimate" {
			sub := s.Contracts[id]
			if sub == nil {
				return outcome(missing)
			}
			if sub.Cycle == 0 {
				return outcome(domain.Conflict)
			}
			plan, units = s.Plans[sub.Plan], sub.Units
		}
		if plan == nil {
			return outcome(missing)
		}
		v, f := plan.Price(units)
		if f != "" {
			return outcome(f)
		}
		return read(id, &v)
	case "earned":
		i := s.Invoices[id]
		if i == nil {
			return outcome(missing)
		}
		if c.Day < 1 || c.Day > s.Today {
			return outcome(domain.Invalid)
		}
		v, f := i.Earned(*s.Plans[i.Plan], c.Day)
		if f != "" {
			return outcome(f)
		}
		return read(id, &v)
	default:
		return outcome(unknown)
	}
}
