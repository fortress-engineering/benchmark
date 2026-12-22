package main

import "network/wire"

type deposit struct {
	Buyer, Cashier    string
	Amount, Unapplied int
}

func (s *salesState) handleDeposit(c wire.Command) wire.Result {
	r := s.Receipts[c.ID]
	if c.Op == "receipt" {
		if r == nil {
			return result("missing")
		}
		return row(c.ID, r.Buyer, r.Cashier, r.Amount, r.Unapplied)
	}
	if r != nil {
		return result("duplicate")
	}
	if s.Buyers[c.Ref] == nil {
		return result("missing")
	}
	if c.Amount <= 0 {
		return result("invalid")
	}
	s.Receipts[c.ID] = &deposit{Buyer: c.Ref, Cashier: c.Actor, Amount: c.Amount, Unapplied: c.Amount}
	return result("ok")
}

type application struct {
	Invoice, Receipt, RateID, Actor string
	Foreign, Principal, Cash        int
}

func (s *salesState) handleApplication(c wire.Command) wire.Result {
	a := s.Applications[c.ID]
	if c.Op == "allocation" {
		if a == nil {
			return result("missing")
		}
		return row(c.ID, a.Invoice, a.Receipt, a.Foreign, a.Principal, a.Cash, a.RateID, a.Actor)
	}
	if a != nil {
		return result("duplicate")
	}
	i := s.Invoices[c.Ref]
	if i == nil {
		return result("missing")
	}
	if i.Status != "open" {
		return result("conflict")
	}
	r := s.Receipts[c.Key]
	if r == nil {
		return result("missing")
	}
	if r.Buyer != i.Buyer {
		return result("mismatch")
	}
	if c.Actor == r.Cashier {
		return result("forbidden")
	}
	if c.Units <= 0 || c.Units > 1_000_000_000 || c.Units > i.Gross-i.PaidForeign {
		return result("invalid")
	}

	// Cash uses today's rate. Principal uses a cumulative proportion so
	// the last payment clears the exact original base obligation.
	b := s.Buyers[i.Buyer]
	rateID := s.Current[b.Currency]
	cash := s.Rates[rateID].convert(c.Units)
	principal := roundedShare(i.Base, i.PaidForeign+c.Units, i.Gross) - i.PaidBase
	if cash == 0 || principal == 0 {
		return result("dust")
	}
	if r.Unapplied < cash {
		return result("funds")
	}

	r.Unapplied -= cash
	i.PaidForeign += c.Units
	i.PaidBase += principal
	i.CashBase += cash
	if i.PaidForeign == i.Gross {
		i.Status = "paid"
	}
	b.Exposure -= principal
	b.RealizedFX += cash - principal
	s.Applications[c.ID] = &application{Invoice: c.Ref, Receipt: c.Key, RateID: rateID, Actor: c.Actor, Foreign: c.Units, Principal: principal, Cash: cash}
	return result("ok")
}
