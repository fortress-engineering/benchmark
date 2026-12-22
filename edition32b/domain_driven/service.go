package main

import (
	"network/decision"
	"network/recourse"
	"network/repairs"
	"network/warranty"
	"network/wire"
)

func init() { wire.Register("service", service) }

type depot struct {
	Today int
	Base  warranty.Register
	Shop  repairs.Workshop
	Books recourse.Ledger
}

func service(previous []byte, c wire.Command, call wire.Call) ([]byte, wire.Result) {
	o := depot{Today: 1, Base: warranty.New(), Shop: repairs.New(), Books: recourse.New()}
	restore(previous, &o)
	if r, ok := o.read(c); ok {
		return previous, r
	}
	d := o.execute(c, serviceGateway{gateway{call}})
	return commit(previous, &o, answer(d))
}

func (o *depot) execute(c wire.Command, peer serviceGateway) decision.Code {
	id, ref, actor, today := c.ID, c.Ref, c.Actor, o.Today
	b, w, l := o.Base, o.Shop, o.Books
	t := w.Tickets[id]
	switch c.Op {
	case "advance":
		if c.Day <= today {
			return "stale"
		}
		if c.Day > 365000 {
			return decision.Invalid
		}
		o.Today = c.Day
		return decision.OK
	case "policy":
		return b.Publish(id, warranty.Policy{SKU: c.SKU, Benefit: c.Amount, Claims: c.Units, Term: c.Day, Deductible: c.Tax})
	case "retire":
		return b.Policies[id].Retire()
	case "enroll":
		return b.Enroll(id, ref, c.Key, actor, today, peer)
	case "transfer":
		return b.Devices[id].Transfer(actor, ref)
	case "retiredevice":
		return b.Devices[id].Retire(actor)
	case "recall":
		return b.Recall(id, c.SKU, c.Site, c.Day, today)
	case "lift":
		return b.Recalls[id].Lift()
	case "ticket":
		return o.intake(c, peer)
	case "diagnose":
		return t.Diagnose(actor, c.Kind, c.Amount)
	case "part":
		return w.Add(id, ref, c.SKU, c.Units, c.Amount)
	case "remove":
		return w.Remove(id)
	case "consent":
		return o.consent(id, actor, c.Amount)
	case "cancel":
		if d := t.Cancel(actor); d != decision.OK {
			return d
		}
		b.Devices[t.Device].Unlock(id)
		return decision.OK
	case "bench":
		return w.Bench(id, c.Site, actor, c.Day, c.Units, today)
	case "schedule", "reschedule":
		return w.Schedule(id, ref, today, c.Op == "reschedule")
	case "reserve":
		return w.Reserve(id, peer)
	case "install":
		return w.Install(id, actor, today, peer)
	case "complete":
		if d := w.Complete(id, actor, today); d != decision.OK {
			return d
		}
		b.Record(t.Device, id, t.Recall, t.Agreed.Benefit)
		l.Invoices[id].Technician = actor
		return decision.OK
	case "payment":
		return l.Collect(id, ref, actor, c.Amount, w.Tickets[ref].Require("repaired"))
	case "release":
		var balance int
		if i := l.Invoices[id]; i != nil {
			balance = i.Balance()
		}
		return t.Release(id, balance, peer)
	case "close":
		if t != nil && t.Status == "closed" {
			return decision.OK
		}
		if d := t.Close(id, today, peer); d != decision.OK {
			return d
		}
		l.Invoices[id].Closed = today
		b.Devices[t.Device].Unlock(id)
		return decision.OK
	case "file":
		return l.File(id, ref, actor, today, w.Tickets[ref].Require("closed"))
	case "assess":
		return l.Claims[id].Assess(actor, c.Amount)
	case "appeal", "accept":
		return l.Claims[id].Respond(actor, c.Op == "appeal")
	case "decide":
		return l.Claims[id].Decide(actor, c.Amount)
	case "snapshot":
		return l.Snapshot(id, c.Site, today)
	}
	return decision.Unknown
}

func (o depot) intake(c wire.Command, peer warranty.Sales) decision.Code {
	if o.Shop.Tickets[c.ID] != nil {
		return decision.Duplicate
	}
	coverage, d := o.Base.Authorize(c.ID, c.Ref, c.Actor, c.Site, c.Key, o.Today, peer)
	if d != decision.OK {
		return d
	}
	o.Shop.Tickets[c.ID] = repairs.Open(repairs.Intake{
		Device: c.Ref, Owner: c.Actor, Site: c.Site, Recall: c.Key, Opened: o.Today,
		Covered: coverage.Covered, Ceiling: coverage.Ceiling, Deductible: coverage.Deductible,
	})
	return decision.OK
}

func (o depot) consent(id, actor string, amount int) decision.Code {
	t := o.Shop.Tickets[id]
	if d := t.Consent(actor, amount); d != decision.OK {
		return d
	}
	o.Books.Invoices[id] = &recourse.Invoice{
		Site: t.Site, Owner: t.Owner, Diagnostician: t.Technician,
		Charges: t.Agreed.Total, Benefit: t.Agreed.Benefit,
	}
	return decision.OK
}
