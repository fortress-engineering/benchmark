package sales

import "network/application"

type Receipt struct {
	Buyer, Cashier    string
	Amount, Unapplied int
}

type Allocation struct {
	Invoice, Receipt, RateID, Actor string
	Foreign, Principal, Cash        int
}

func (o *Office) Deposit(id, buyer string, amount int, actor string) application.Status {
	if o.Receipts[id] != nil {
		return application.Duplicate
	}
	if o.Buyers[buyer] == nil {
		return application.Missing
	}
	if amount <= 0 {
		return application.Invalid
	}
	o.Receipts[id] = &Receipt{Buyer: buyer, Cashier: actor, Amount: amount, Unapplied: amount}
	return application.OK
}

func (o *Office) Apply(id, invoice, receipt string, foreign int, actor string) application.Status {
	if o.Applications[id] != nil {
		return application.Duplicate
	}
	i := o.Invoices[invoice]
	if i == nil {
		return application.Missing
	}
	if i.Status != "open" {
		return application.Conflict
	}
	r := o.Receipts[receipt]
	if r == nil {
		return application.Missing
	}
	if r.Buyer != i.Buyer {
		return "mismatch"
	}
	if actor == r.Cashier {
		return application.Forbidden
	}
	if foreign <= 0 || foreign > 1_000_000_000 || foreign > i.Gross-i.PaidForeign {
		return application.Invalid
	}

	// Cash follows today's rate. Principal tracks the rounded cumulative
	// share of the original invoice, so installments cannot leak cents.
	b := o.Buyers[i.Buyer]
	rate := o.Current[b.Currency]
	cash := o.Rates[rate].Convert(foreign)
	principal := fraction(i.Base, i.PaidForeign+foreign, i.Gross) - i.PaidBase
	if cash <= 0 || principal <= 0 {
		return "dust"
	}
	if r.Unapplied < cash {
		return "funds"
	}

	r.Unapplied -= cash
	i.PaidForeign += foreign
	i.PaidBase += principal
	i.CashBase += cash
	if i.PaidForeign == i.Gross {
		i.Status = "paid"
	}
	b.Exposure -= principal
	b.RealizedFX += cash - principal
	o.Applications[id] = &Allocation{Invoice: invoice, Receipt: receipt, RateID: rate, Actor: actor, Foreign: foreign, Principal: principal, Cash: cash}
	return application.OK
}
