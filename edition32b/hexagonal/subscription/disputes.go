package subscription

import "network/application"

type Decision struct {
	Invoice, Owner, Status, Resolver string
	Requested, Credit                int
}

func (r *Register) Dispute(id, invoice, actor string, amount int) application.Status {
	if r.Disputes[id] != nil {
		return application.Duplicate
	}
	i := r.Invoices[invoice]
	if i == nil {
		return application.Missing
	}
	if i.Status != "open" {
		return application.Conflict
	}
	if i.Owner != actor {
		return application.Forbidden
	}
	if r.Today > i.Due {
		return "late"
	}
	if i.Dispute != "" {
		return application.Duplicate
	}
	if amount < 1 || amount > i.Balance() {
		return application.Invalid
	}
	r.Disputes[id] = &Decision{Invoice: invoice, Owner: actor, Requested: amount, Status: "pending"}
	i.Dispute, i.Status = id, "disputed"
	return application.OK
}

func (r *Register) Resolve(id, actor string, amount int) application.Status {
	d := r.Disputes[id]
	if d == nil {
		return application.Missing
	}
	if d.Status != "pending" {
		return application.Conflict
	}
	if actor == d.Owner {
		return application.Forbidden
	}
	if amount < 0 || amount > d.Requested {
		return application.Invalid
	}
	d.Credit, d.Resolver, d.Status = amount, actor, "resolved"
	i := r.Invoices[d.Invoice]
	i.Credit = amount
	i.updateBalanceStatus()
	return application.OK
}
