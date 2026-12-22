package main

import "network/wire"

type collection struct {
	Invoice, Actor, Status string
	PromiseDay, Principal  int
}

func (s *salesState) handleCollection(c wire.Command) wire.Result {
	k := s.Cases[c.ID]
	if c.Op == "chase" {
		if k != nil {
			return result("duplicate")
		}
		i := s.Invoices[c.Ref]
		if i == nil {
			return result("missing")
		}
		if i.Status != "open" || s.Today <= i.Due {
			return result("notdue")
		}
		if c.Day <= s.Today {
			return result("invalid")
		}
		for _, prior := range s.Cases {
			if prior.Invoice == c.Ref && prior.Status == "promised" {
				return result("duplicate")
			}
		}
		s.Cases[c.ID] = &collection{Invoice: c.Ref, Actor: c.Actor, Status: "promised", PromiseDay: c.Day, Principal: i.outstanding()}
		return result("ok")
	}
	if k == nil {
		return result("missing")
	}
	if c.Op == "collection" {
		return row(c.ID, k.Invoice, k.PromiseDay, k.Principal, k.Actor, k.Status)
	}
	if k.Status != "promised" {
		return result("conflict")
	}
	i := s.Invoices[k.Invoice]
	switch {
	case i.Status == "paid":
		k.Status = "resolved"
	case s.Today > k.PromiseDay:
		k.Status = "broken"
		s.Buyers[i.Buyer].Status = "blocked"
	default:
		return result("early")
	}
	return result("ok")
}
