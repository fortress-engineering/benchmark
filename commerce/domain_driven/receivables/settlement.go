package receivables

import (
	"network/decision"
	"network/exchange"
)

type Invoice struct {
	Sale, Buyer, Issuer, Status                       string
	Gross, Base, Due, PaidForeign, PaidBase, CashBase int
}
type Receipt struct {
	Buyer, Cashier    string
	Amount, Unapplied int
}
type Application struct {
	Invoice, Receipt, RateID, Actor string
	Foreign, Principal, Cash        int
}

func (l Ledger) Issue(id, sale, buyer, issuer string, gross, base, today int) {
	l.Invoices[id] = &Invoice{Sale: sale, Buyer: buyer, Issuer: issuer, Status: "open", Gross: gross, Base: base, Due: today + l.Buyers[buyer].Terms}
}
func (l Ledger) Deposit(id, buyer, cashier string, amount int) decision.Code {
	if l.Receipts[id] != nil {
		return decision.Duplicate
	}
	if l.Buyers[buyer] == nil {
		return decision.Missing
	}
	if amount <= 0 {
		return decision.Invalid
	}
	l.Receipts[id] = &Receipt{buyer, cashier, amount, amount}
	return decision.OK
}

type Exchange interface {
	Spot(currency string) exchange.Rate
}

func (l Ledger) Apply(id, invoice, receipt, actor string, foreign int, market Exchange) decision.Code {
	if l.Applications[id] != nil {
		return decision.Duplicate
	}
	i := l.Invoices[invoice]
	if i == nil {
		return decision.Missing
	}
	if i.Status != "open" {
		return decision.Conflict
	}
	r := l.Receipts[receipt]
	if r == nil {
		return decision.Missing
	}
	if r.Buyer != i.Buyer {
		return "mismatch"
	}
	if actor == r.Cashier {
		return decision.Forbidden
	}
	if foreign < 1 || foreign > 1_000_000_000 || foreign > i.Gross-i.PaidForeign {
		return decision.Invalid
	}
	b := l.Buyers[i.Buyer]
	rate := market.Spot(b.Currency)
	cash := rate.Convert(foreign)
	// Rounding each installment separately could leave residual principal.
	paid := exchange.Share(i.Base, i.PaidForeign+foreign, i.Gross)
	principal := paid - i.PaidBase
	if cash <= 0 || principal <= 0 {
		return "dust"
	}
	if cash > r.Unapplied {
		return "funds"
	}
	r.Unapplied -= cash
	i.PaidForeign += foreign
	i.PaidBase = paid
	i.CashBase += cash
	if i.PaidForeign == i.Gross {
		i.Status = "paid"
	}
	b.Relieve(principal)
	b.RealizedFX += cash - principal
	l.Applications[id] = &Application{invoice, receipt, rate.ID, actor, foreign, principal, cash}
	return decision.OK
}
