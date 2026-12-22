package main

import (
	"network/decision"
	"network/equipment"
	"network/hire"
	"network/rentalaccounts"
	"network/wire"
)

func init() { wire.Register("rental", rental) }

type rentalOffice struct {
	Today int
	hire.Desk
}

func rental(previous []byte, c wire.Command, call wire.Call) ([]byte, wire.Result) {
	o := rentalOffice{Today: 1, Desk: hire.Desk{Calendar: hire.New(), Register: equipment.New(), Accounts: rentalaccounts.New()}}
	restore(previous, &o)
	if r, ok := o.read(c); ok {
		return previous, r
	}
	d := o.execute(c, rentalGateway{gateway{call}})
	return commit(previous, &o, answer(d))
}

func (o *rentalOffice) execute(c wire.Command, peer rentalGateway) decision.Code {
	id, ref, actor, today := c.ID, c.Ref, c.Actor, o.Today
	r, a := o.Register, o.Accounts
	switch c.Op {
	case "advance":
		if c.Day <= today || c.Day > 365000 {
			return "stale"
		}
		o.Today = c.Day
		return decision.OK
	case "class":
		return r.Define(id, equipment.Class{SKU: c.SKU, Life: c.Units, Cost: c.Amount, Interval: c.Day, Salvage: c.Tax})
	case "acquire":
		return r.Acquire(id, ref, c.Site, actor, today)
	case "reserve":
		return r.Reserve(id, peer.stock())
	case "commission":
		return r.Commission(id, today, peer.stock())
	case "retire":
		return r.Assets[id].Retire(actor, today, c.Amount, len(o.Active(id)) > 0)
	case "snapshot":
		return r.Snapshot(id, c.Site, today)
	case "rate":
		return o.Rate(id, hire.Tariff{Class: ref, Daily: c.Amount, Included: c.Units, Excess: c.Tax})
	case "renter":
		return a.Enroll(id, ref, c.Amount, c.Day, today, peer)
	case "insure":
		return a.Renters[id].Insure(c.Day)
	case "deposit", "withdraw":
		return a.Move(id, ref, c.Amount, c.Op == "withdraw")
	case "book":
		return o.Book(id, ref, c.Key, actor, c.Day, c.Units, today)
	case "extend":
		return o.Extend(id, c.Units, today)
	case "cancel":
		return o.Cancel(id, actor)
	case "pickup":
		return o.Pickup(id, actor, today, peer)
	case "return":
		return o.Return(id, actor, c.Units, today)
	case "assess":
		return o.Assess(id, actor, c.Kind, c.Amount, today)
	case "pay":
		return a.Pay(id, ref, actor, c.Amount, o.Bookings[ref].Require("assessed"))
	case "settle":
		if d := o.Bookings[id].Require("assessed"); d != decision.OK {
			return d
		}
		return a.Invoices[id].Settle(id, peer)
	case "inspect":
		return r.Assets[id].Inspect(actor, c.Kind, today)
	case "work":
		return r.Plan(id, ref, c.SKU, actor, c.Units, c.Amount)
	case "secure":
		return r.Secure(id, peer.parts())
	case "install":
		return r.Jobs[id].Install(id, actor, peer.parts())
	case "certify":
		return r.Certify(id, actor, c.Kind, today)
	}
	return decision.Unknown
}
