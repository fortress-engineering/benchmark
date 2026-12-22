package main

import (
	"network/decision"
	"network/payables"
	"network/receiving"
	"network/sourcing"
	"network/wire"
)

func init() { wire.Register("supply", supply) }

type office struct {
	Today    int
	Desk     sourcing.Desk
	Receipts receiving.Schedule
	Bills    payables.Ledger
}

func supply(previous []byte, c wire.Command, call wire.Call) ([]byte, wire.Result) {
	o := office{Today: 1, Desk: sourcing.New(), Receipts: receiving.New(), Bills: payables.Ledger{}}
	restore(previous, &o)
	if r, ok := o.read(c); ok {
		return previous, r
	}
	d := o.execute(c, gateway{call})
	return commit(previous, &o, answer(d))
}

func (o *office) execute(c wire.Command, peer gateway) decision.Code {
	s, r, b := o.Desk, o.Receipts, o.Bills
	id, today := c.ID, o.Today
	switch c.Op {
	case "advance":
		if c.Day <= today || c.Day > 365000 {
			return "stale"
		}
		o.Today = c.Day
		return decision.OK
	case "supplier":
		return s.Enroll(id, c.Kind, c.Amount, c.Day)
	case "suspend", "reinstate":
		return s.Vendors[id].SetSuspended(c.Op == "suspend")
	case "revise":
		return s.Vendors[id].Revise(c.Amount, c.Day)
	case "terms":
		return s.Sign(id, sourcing.Agreement{Vendor: c.Ref, SKU: c.SKU, Price: c.Amount, Lot: c.Units, Rate: c.Tax, Expiry: c.Day}, today)
	case "rescind":
		return s.Agreements[id].Rescind()
	case "plan":
		return s.Plans.Create(id, c.Site, c.SKU, c.Units, c.Amount)
	case "survey":
		return s.Plans[id].Survey(today, peer)
	case "solicit":
		return s.Solicit(id, c.Ref, c.Actor, c.Units, c.Day, today)
	case "bid":
		return s.Bid(id, c.Ref, c.Key, c.Amount, c.Day, today)
	case "withdraw":
		return s.Withdraw(id, c.Actor)
	case "award":
		return o.award(id, c.Ref, c.Actor)
	case "terminate":
		p := r.Purchases[id]
		if d := p.Terminate(c.Actor); d != decision.OK {
			return d
		}
		s.Vendors[p.Vendor].Release(p.Gross)
		return decision.OK
	case "slot":
		return r.Open(id, c.Site, c.Day, c.Units, today)
	case "book":
		return r.Book(id, c.Ref, c.Key, c.Units, today)
	case "arrive":
		return r.Arrive(id, c.Actor, today)
	case "accept":
		return r.Loads[id].Accept(c.Actor)
	case "putaway":
		return r.PutAway(id, peer)
	case "invoice":
		return o.invoice(id, c.Ref, c.Actor, payables.Amount{Gross: c.Amount, Tax: c.Tax})
	case "resolve":
		return b[id].Resolve(c.Actor, payables.Amount{Gross: c.Amount, Tax: c.Tax})
	case "approve":
		return b[id].Approve(c.Actor)
	case "remit":
		return b[id].Remit(id, peer)
	case "clear":
		paid, d := b[id].Clear(id, today, peer)
		if paid {
			load := r.Loads[b[id].Consignment]
			p := r.Purchases[load.Purchase]
			if p.Settle(load.Units) {
				s.Vendors[p.Vendor].Release(p.Gross)
			}
		}
		return d
	}
	return decision.Unknown
}

func (o office) delinquencies() sourcing.Delinquencies {
	overdue := sourcing.Delinquencies{}
	for id, balance := range o.Bills.Aging(o.Today) {
		overdue[id] = balance.Arrears() > 0
	}
	return overdue
}

func (o office) award(id, tender, actor string) decision.Code {
	if o.Receipts.Purchases[id] != nil {
		return decision.Duplicate
	}
	a, d := o.Desk.Award(tender, actor, o.Today, o.delinquencies())
	if d != decision.OK {
		return d
	}
	o.Receipts.Purchases[id] = receiving.Order(receiving.Terms{
		Vendor: a.Vendor, Quote: a.ID, Awarder: actor, Site: a.Site, SKU: a.SKU,
		Units: a.Units, Price: a.Price, Gross: a.Gross, Tax: a.Tax, Arrival: a.Arrival, Days: a.Days,
	})
	return decision.OK
}

func (o office) invoice(id, ref, actor string, value payables.Amount) decision.Code {
	if o.Bills[id] != nil {
		return decision.Duplicate
	}
	load := o.Receipts.Loads[ref]
	if load == nil {
		return decision.Missing
	}
	if load.Status != "stocked" {
		return decision.Conflict
	}
	p := o.Receipts.Purchases[load.Purchase]
	obligation := payables.Obligation{
		Consignment: ref, Vendor: p.Vendor, Clerk: load.Clerk, Awarder: p.Awarder, Days: p.Days,
		Allocated: payables.Amount{Gross: load.Gross, Tax: load.Tax},
	}
	if d := o.Bills.Submit(id, actor, value, obligation, o.Today); d != decision.OK {
		return d
	}
	p.Invoice(load.Units)
	return decision.OK
}
