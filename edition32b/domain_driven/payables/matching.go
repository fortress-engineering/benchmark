// Package payables distinguishes a supplier's submission from the
// obligation established by the purchase and accepted goods.
package payables

import "network/decision"

type Amount struct{ Gross, Tax int }
type Obligation struct {
	Consignment, Vendor, Clerk, Awarder string
	Allocated                           Amount
	Days                                int
}
type Bill struct {
	Obligation
	Submitted                             Amount
	Submitter, Resolver, Approver, Status string
	Due, PaidDay                          int
}
type Ledger map[string]*Bill

func (l Ledger) Submit(id, actor string, value Amount, o Obligation, today int) decision.Code {
	if l[id] != nil {
		return decision.Duplicate
	}
	for _, b := range l {
		if b.Consignment == o.Consignment {
			return decision.Duplicate
		}
	}
	if value.Gross <= 0 || value.Tax < 0 || value.Tax > value.Gross {
		return decision.Invalid
	}
	b := &Bill{Obligation: o, Submitted: value, Submitter: actor, Due: today + o.Days, Status: "pending"}
	if value != o.Allocated {
		b.Status = "disputed"
	}
	l[id] = b
	return decision.OK
}

func (b *Bill) Resolve(actor string, value Amount) decision.Code {
	if b == nil {
		return decision.Missing
	}
	if b.Status != "disputed" {
		return decision.Conflict
	}
	if actor == b.Submitter {
		return decision.Forbidden
	}
	if value != b.Allocated {
		return "mismatch"
	}
	b.Status, b.Resolver = "pending", actor
	return decision.OK
}
func (b *Bill) Approve(actor string) decision.Code {
	if b == nil {
		return decision.Missing
	}
	if b.Status != "pending" {
		return decision.Conflict
	}
	if actor == b.Submitter || actor == b.Resolver || actor == b.Clerk || actor == b.Awarder {
		return decision.Forbidden
	}
	b.Status, b.Approver = "approved", actor
	return decision.OK
}
