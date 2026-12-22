// Package recourse separates customer debt from manufacturer recovery.
// A partial assessment has no book value until the dispute is settled.
package recourse

import "network/decision"

type Invoice struct {
	Site, Owner, Diagnostician, Technician, Claim string
	Charges, Benefit, Paid, Closed                int
}

func (i *Invoice) Balance() int { return i.Charges - i.Benefit - i.Paid }

type Receipt struct {
	Ticket, Collector string
	Amount            int
}
type Ledger struct {
	Invoices map[string]*Invoice
	Receipts map[string]Receipt
	Claims   map[string]*Claim
	Reports  map[string]Report
}

func New() Ledger {
	return Ledger{Invoices: map[string]*Invoice{}, Receipts: map[string]Receipt{}, Claims: map[string]*Claim{}, Reports: map[string]Report{}}
}

func (l Ledger) Collect(id, ref, actor string, amount int, eligible decision.Code) decision.Code {
	if _, ok := l.Receipts[id]; ok {
		return decision.Duplicate
	}
	if eligible != decision.OK {
		return eligible
	}
	i := l.Invoices[ref]
	if actor == i.Owner || actor == i.Technician {
		return decision.Forbidden
	}
	if amount <= 0 || amount > 30000000000 || amount > i.Balance() {
		return decision.Invalid
	}
	l.Receipts[id] = Receipt{Ticket: ref, Collector: actor, Amount: amount}
	i.Paid += amount
	return decision.OK
}

type Recovery struct{ Approved, WriteOff int }

func (l Ledger) Recovery(i *Invoice) Recovery {
	c := l.Claims[i.Claim]
	if c == nil || c.Status != "settled" {
		return Recovery{}
	}
	return Recovery{Approved: c.Approved, WriteOff: i.Benefit - c.Approved}
}

type Report struct {
	Site                                                                              string
	Day, Count, Charges, Benefit, Paid, Outstanding, Unsettled, Recovered, WrittenOff int
}

func (l Ledger) Snapshot(id, site string, today int) decision.Code {
	if _, ok := l.Reports[id]; ok {
		return decision.Duplicate
	}
	r := Report{Site: site, Day: today}
	for _, i := range l.Invoices {
		if i.Site != site {
			continue
		}
		recovery := l.Recovery(i)
		r.Count++
		r.Charges += i.Charges
		r.Benefit += i.Benefit
		r.Paid += i.Paid
		r.Outstanding += i.Balance()
		r.Recovered += recovery.Approved
		r.WrittenOff += recovery.WriteOff
	}
	r.Unsettled = r.Benefit - r.Recovered - r.WrittenOff
	l.Reports[id] = r
	return decision.OK
}
