// Package billing owns telemetry invoices, their disputes and cash movements.
package billing

import (
	"network/decision"
	"network/metering"
)

type Accounts struct {
	Invoices    map[string]*Invoice
	Disputes    map[string]*Dispute
	Deposits    map[string]*Deposit
	Allocations map[string]Allocation
	Reports     map[string]Report
}

func New() Accounts {
	return Accounts{Invoices: map[string]*Invoice{}, Disputes: map[string]*Dispute{}, Deposits: map[string]*Deposit{}, Allocations: map[string]Allocation{}, Reports: map[string]Report{}}
}

type Invoice struct {
	metering.Statement
	Due, Paid, Credit int
	Status, Dispute   string
	Exported          bool
}

func (a Accounts) Issue(id string, s metering.Statement, today int) {
	a.Invoices[id] = &Invoice{Statement: s, Due: today + 7, Status: "open"}
}

func (a Accounts) Settled(id string) bool {
	i := a.Invoices[id]
	return i != nil && i.Status == "settled"
}

func (i *Invoice) Balance() int { return i.Price.Total - i.Paid - i.Credit }

func (i *Invoice) open() decision.Code {
	if i == nil {
		return decision.Missing
	}
	if i.Status != "open" {
		return decision.Conflict
	}
	return decision.OK
}

func (i *Invoice) updateStatus() {
	i.Status = "open"
	if i.Balance() == 0 {
		i.Status = "settled"
	}
}

type Dispute struct {
	Invoice, Owner, Status, Resolver string
	Requested, Credit                int
}

func (a Accounts) Dispute(id, invoice, actor string, amount, today int) decision.Code {
	if a.Disputes[id] != nil {
		return decision.Duplicate
	}
	i := a.Invoices[invoice]
	if d := i.open(); d != decision.OK {
		return d
	}
	if actor != i.Owner {
		return decision.Forbidden
	}
	if today > i.Due {
		return "late"
	}
	if i.Dispute != "" {
		return decision.Duplicate
	}
	if amount <= 0 || amount > i.Balance() {
		return decision.Invalid
	}
	i.Dispute, i.Status = id, "disputed"
	a.Disputes[id] = &Dispute{Invoice: invoice, Owner: actor, Status: "pending", Requested: amount}
	return decision.OK
}

func (a Accounts) Resolve(id, actor string, credit int) decision.Code {
	d := a.Disputes[id]
	if d == nil {
		return decision.Missing
	}
	if d.Status != "pending" {
		return decision.Conflict
	}
	if d.Owner == actor {
		return decision.Forbidden
	}
	if credit < 0 || credit > d.Requested {
		return decision.Invalid
	}
	d.Resolver, d.Credit, d.Status = actor, credit, "resolved"
	i := a.Invoices[d.Invoice]
	i.Credit = credit
	i.updateStatus()
	return decision.OK
}
