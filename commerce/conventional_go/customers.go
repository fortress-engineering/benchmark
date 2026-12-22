package main

import "network/wire"

type buyer struct {
	Currency, Status                   string
	Limit, Terms, Exposure, RealizedFX int
}

func validLimit(amount int) bool {
	return amount > 0 && amount <= 1_000_000_000_000
}

func (s *salesState) handleBuyer(c wire.Command) wire.Result {
	b := s.Buyers[c.ID]
	if c.Op == "customer" {
		if b != nil {
			return result("duplicate")
		}
		if !validLimit(c.Amount) || c.Day < 1 || c.Day > 90 {
			return result("invalid")
		}
		s.Buyers[c.ID] = &buyer{Currency: c.Kind, Status: "active", Limit: c.Amount, Terms: c.Day}
		return result("ok")
	}
	if b == nil {
		return result("missing")
	}
	switch c.Op {
	case "block":
		if b.Status != "active" {
			return result("conflict")
		}
		b.Status = "blocked"
	case "release":
		if b.Status != "blocked" {
			return result("conflict")
		}
		b.Status = "active"
	case "limit":
		if !validLimit(c.Amount) {
			return result("invalid")
		}
		if c.Amount < b.Exposure {
			return result("exposure")
		}
		b.Limit = c.Amount
	case "account":
		return row(c.ID, b.Currency, b.Limit, b.Terms, b.Status, b.Exposure, s.age(c.ID).pastDue(), b.RealizedFX)
	case "age":
		a := s.age(c.ID)
		return row(c.ID, a.current, a.days1to30, a.days31to60, a.older)
	}
	return result("ok")
}

type buyerStatement struct {
	Buyer                                         string
	Day, Exposure, PastDue, RealizedFX, Unapplied int
}

func (s *salesState) handleStatement(c wire.Command) wire.Result {
	st := s.Statements[c.ID]
	if c.Op == "history" {
		if st == nil {
			return result("missing")
		}
		return row(c.ID, st.Buyer, st.Day, st.Exposure, st.PastDue, st.RealizedFX, st.Unapplied)
	}
	if st != nil {
		return result("duplicate")
	}
	b := s.Buyers[c.Ref]
	if b == nil {
		return result("missing")
	}
	st = &buyerStatement{Buyer: c.Ref, Day: s.Today, Exposure: b.Exposure, PastDue: s.age(c.Ref).pastDue(), RealizedFX: b.RealizedFX}
	for _, r := range s.Receipts {
		if r.Buyer == c.Ref {
			st.Unapplied += r.Unapplied
		}
	}
	s.Statements[c.ID] = st
	return result("ok")
}
