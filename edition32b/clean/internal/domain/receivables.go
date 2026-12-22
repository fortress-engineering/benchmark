package domain

import "math/bits"

type Receivable struct {
	Sale, Buyer, Issuer, Status                       string
	Gross, Base, Due, PaidForeign, PaidBase, CashBase int
}

func (s *Sale) Bill(id, sale, actor string, today, terms int, offer Offer) (*Receivable, Fault) {
	if s.Status != "exported" {
		return nil, Conflict
	}
	if s.Invoice != "" {
		return nil, "duplicate"
	}
	if actor == s.Actor || actor == s.Picker {
		return nil, Forbidden
	}
	s.Invoice = id
	return &Receivable{Sale: sale, Buyer: offer.Buyer, Issuer: actor, Status: "open", Gross: offer.Gross, Base: offer.Base, Due: today + terms}, ""
}

type Deposit struct {
	Buyer, Cashier    string
	Amount, Unapplied int
}

type Allocation struct {
	Invoice, Receipt, Actor, RateID string
	Foreign, Principal, Cash        int
}

// Gross can reach two billion and base ten billion. Keep the full
// product so that even the final half-cent comparison is exact.
func (i Receivable) cumulativePrincipal(foreign int) int {
	hi, lo := bits.Mul64(uint64(i.Base), uint64(foreign))
	q, r := bits.Div64(hi, lo, uint64(i.Gross))
	if 2*r >= uint64(i.Gross) {
		q++
	}
	return int(q)
}

func (i *Receivable) Apply(a *Allocation, payment *Deposit, buyer *Buyer, rate ExchangeRate) Fault {
	if payment.Buyer != i.Buyer {
		return "mismatch"
	}
	if a.Actor == payment.Cashier {
		return Forbidden
	}
	if a.Foreign <= 0 || a.Foreign > 1_000_000_000 || a.Foreign > i.Gross-i.PaidForeign {
		return Invalid
	}
	cumulative := i.PaidForeign + a.Foreign
	principal := i.cumulativePrincipal(cumulative) - i.PaidBase
	cash := rate.Convert(a.Foreign)
	if cash == 0 || principal == 0 {
		return "dust"
	}
	if cash > payment.Unapplied {
		return "funds"
	}
	a.Principal, a.Cash = principal, cash
	payment.Unapplied -= cash
	buyer.Exposure -= principal
	buyer.RealizedFX += cash - principal
	i.PaidForeign = cumulative
	i.PaidBase += principal
	i.CashBase += cash
	if cumulative == i.Gross {
		i.Status = "paid"
	}
	return ""
}
