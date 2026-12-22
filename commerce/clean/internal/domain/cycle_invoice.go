package domain

type CycleInvoice struct {
	BillingCycle
	Price                            MeteredPrice
	Contract, Owner, Status, Dispute string
	Due, Paid, Credit                int
	Exported                         bool
}

func (i CycleInvoice) Balance() int { return i.Price.Total() - i.Paid - i.Credit }

type WalletDeposit struct {
	Owner           string
	Amount, Applied int
}

type WalletPayment struct {
	Invoice, Deposit string
	Amount           int
}

func (i *CycleInvoice) Pay(d *WalletDeposit, amount int) Fault {
	if i.Status != "open" {
		return Conflict
	}
	if d.Owner != i.Owner {
		return "mismatch"
	}
	if amount <= 0 || amount > i.Balance() {
		return Invalid
	}
	if amount > d.Amount-d.Applied {
		return "funds"
	}
	d.Applied += amount
	i.Paid += amount
	i.updateStatus()
	return ""
}

func (i *CycleInvoice) updateStatus() {
	i.Status = "open"
	if i.Balance() == 0 {
		i.Status = "settled"
	}
}

type InvoiceDispute struct {
	Invoice, Owner, Status, Resolver string
	Requested, Credit                int
}

func (i *CycleInvoice) Contest(id, invoice, owner string, today, amount int) (*InvoiceDispute, Fault) {
	if i.Status != "open" {
		return nil, Conflict
	}
	if owner != i.Owner {
		return nil, Forbidden
	}
	if today > i.Due {
		return nil, "late"
	}
	if i.Dispute != "" {
		return nil, "duplicate"
	}
	if amount <= 0 || amount > i.Balance() {
		return nil, Invalid
	}
	i.Status, i.Dispute = "disputed", id
	return &InvoiceDispute{Invoice: invoice, Owner: owner, Status: "pending", Requested: amount}, ""
}

func (d *InvoiceDispute) Resolve(i *CycleInvoice, actor string, amount int) Fault {
	if d.Status != "pending" {
		return Conflict
	}
	if d.Owner == actor {
		return Forbidden
	}
	if amount < 0 || amount > d.Requested {
		return Invalid
	}
	d.Resolver, d.Status, d.Credit = actor, "resolved", amount
	i.Credit = amount
	i.updateStatus()
	return ""
}

type CycleEarnings struct {
	Flat, Variable, Tax, Credit int
}

func (e CycleEarnings) Net() int { return e.Flat + e.Variable - e.Credit }

// Reprice the cumulative corrected quantity, including the allowance only once.
func (i CycleInvoice) Earned(plan MeteredPlan, day int) (CycleEarnings, Fault) {
	if day < i.Start {
		return CycleEarnings{}, ""
	}
	if day >= i.End {
		return CycleEarnings{Flat: i.Price.Flat, Variable: i.Price.Variable, Tax: i.Price.Tax, Credit: i.Credit}, ""
	}
	units := 0
	for date, n := range i.Daily {
		if date <= day {
			units += n
		}
	}
	price, f := plan.Price(units)
	if f != "" {
		return CycleEarnings{}, f
	}
	return CycleEarnings{Flat: i.Price.Flat * (day - i.Start + 1) / (i.End - i.Start + 1), Variable: price.Variable}, ""
}

type SubscriptionReport struct {
	Owner                                                         string
	Day, Cycles, Gross, Credit, Paid, PendingCash, Exported, Owed int
}

func (r *SubscriptionReport) Include(i CycleInvoice) {
	r.Cycles++
	r.Gross += i.Price.Total()
	r.Credit += i.Credit
	r.Paid += i.Paid
	r.Owed += i.Balance()
	if i.Exported {
		r.Exported += i.Paid
	} else {
		r.PendingCash += i.Paid
	}
}
