// Package receivables owns buyer credit, billing and cash application.
// A commitment consumes credit once, before any invoice exists.
package receivables

import "network/decision"

type Ledger struct {
	Buyers       map[string]*Buyer
	Invoices     map[string]*Invoice
	Receipts     map[string]*Receipt
	Applications map[string]*Application
	Cases        map[string]*Promise
	Statements   map[string]*Statement
}

func New() Ledger {
	return Ledger{map[string]*Buyer{}, map[string]*Invoice{}, map[string]*Receipt{}, map[string]*Application{}, map[string]*Promise{}, map[string]*Statement{}}
}

type Buyer struct {
	Currency, Status                   string
	Limit, Terms, Exposure, RealizedFX int
}

func (l Ledger) Enroll(id, currency string, limit, terms int) decision.Code {
	if l.Buyers[id] != nil {
		return decision.Duplicate
	}
	if terms < 1 || terms > 90 {
		return decision.Invalid
	}
	b := &Buyer{Currency: currency, Terms: terms, Status: "active"}
	if d := b.Revise(limit); d != decision.OK {
		return d
	}
	l.Buyers[id] = b
	return decision.OK
}
func (b *Buyer) Revise(limit int) decision.Code {
	if b == nil {
		return decision.Missing
	}
	if limit < 1 || limit > 1_000_000_000_000 {
		return decision.Invalid
	}
	if limit < b.Exposure {
		return "exposure"
	}
	b.Limit = limit
	return decision.OK
}
func (b *Buyer) SetBlocked(block bool) decision.Code {
	if b == nil {
		return decision.Missing
	}
	if (b.Status == "blocked") == block {
		return decision.Conflict
	}
	if block {
		b.Status = "blocked"
	} else {
		b.Status = "active"
	}
	return decision.OK
}
func (b *Buyer) Eligible() decision.Code {
	if b == nil {
		return decision.Missing
	}
	if b.Status == "blocked" {
		return "blocked"
	}
	return decision.OK
}
func (l Ledger) CheckStanding(id string, today int) decision.Code {
	if d := l.Buyers[id].Eligible(); d != decision.OK {
		return d
	}
	if l.Age(id, today).PastDue() > 0 {
		return "overdue"
	}
	return decision.OK
}
func (b *Buyer) Commit(base int) decision.Code {
	if base > b.Limit-b.Exposure {
		return "credit"
	}
	b.Exposure += base
	return decision.OK
}
func (b *Buyer) Relieve(principal int) {
	if principal <= 0 || principal > b.Exposure {
		panic("unbacked credit release")
	}
	b.Exposure -= principal
}

type Statement struct {
	Buyer                                         string
	Day, Exposure, PastDue, RealizedFX, Unapplied int
}

func (l Ledger) Seal(id, buyer string, today int) decision.Code {
	if l.Statements[id] != nil {
		return decision.Duplicate
	}
	b := l.Buyers[buyer]
	if b == nil {
		return decision.Missing
	}
	cash := 0
	for _, r := range l.Receipts {
		if r.Buyer == buyer {
			cash += r.Unapplied
		}
	}
	l.Statements[id] = &Statement{buyer, today, b.Exposure, l.Age(buyer, today).PastDue(), b.RealizedFX, cash}
	return decision.OK
}
