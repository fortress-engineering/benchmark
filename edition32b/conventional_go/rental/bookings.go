package rental

import "network/wire"

type booking struct {
	Asset, Tariff, Renter, Status string
	Start, End, Security          int
	Picked, Returned, StartMeter  int
	Invoice                       *invoice
}

func (r *registry) book(c wire.Command) wire.Result {
	if r.Bookings[c.ID] != nil {
		return result("duplicate")
	}
	a, rate := r.Assets[c.Ref], r.Rates[c.Key]
	if a == nil || rate == nil || r.Renters[c.Actor] == nil {
		return result("missing")
	}
	if !r.validPeriod(c.Day, c.Units) {
		return result("invalid")
	}
	if a.Status != "available" {
		return result("conflict")
	}
	if a.Class != rate.Class {
		return result("mismatch")
	}
	b := &booking{Asset: c.Ref, Tariff: c.Key, Renter: c.Actor, Status: "reserved", Start: c.Day}
	if reply := r.reserveThrough(b, c.Day+c.Units-1); reply.Code != "ok" {
		return reply
	}
	r.Bookings[c.ID] = b
	return result("ok")
}

func (r *registry) reserveThrough(b *booking, end int) wire.Result {
	if !r.inspected(r.Assets[b.Asset], end) {
		return result("inspection")
	}
	if r.overlaps(b.Asset, b.Start, end, b) {
		return result("busy")
	}
	account := r.Renters[b.Renter]
	if account.Insurance < end {
		return result("insurance")
	}
	held, owed := r.balances(b.Renter)
	if owed != 0 {
		return result("debt")
	}
	security := (end - b.Start + 1) * r.Rates[b.Tariff].Daily
	if security-b.Security > account.Escrow-held {
		return result("funds")
	}
	b.End, b.Security = end, security
	return result("ok")
}

func (r *registry) manage(b *booking, c wire.Command, call wire.Call) wire.Result {
	switch c.Op {
	case "booking":
		return row(c.ID, b.Asset, b.Tariff, b.Renter, b.Start, b.End, b.Security, b.Status, b.Picked, b.Returned)
	case "extend":
		if b.Status != "reserved" && b.Status != "out" {
			return result("conflict")
		}
		if r.Today > b.End {
			return result("late")
		}
		end := b.End + c.Units
		if c.Units <= 0 || end-b.Start+1 > 365 || end > lastDay {
			return result("invalid")
		}
		return r.reserveThrough(b, end)
	case "cancel", "pickup":
		if b.Status != "reserved" {
			return result("conflict")
		}
		if b.Renter != c.Actor {
			return result("forbidden")
		}
		if c.Op == "cancel" {
			b.Status = "cancelled"
			return result("ok")
		}
		return r.pickup(b, call)
	case "return":
		return r.takeBack(b, c)
	case "assess":
		return r.assess(b, c)
	case "invoice", "settle":
		if b.Invoice == nil {
			return result("conflict")
		}
		if c.Op == "settle" {
			return b.Invoice.settle(c.ID, call)
		}
		return b.Invoice.view(c)
	default:
		return result("unknown")
	}
}

func (r *registry) pickup(b *booking, call wire.Call) wire.Result {
	if r.Today < b.Start || r.Today > b.End {
		return result("window")
	}
	a := r.Assets[b.Asset]
	if a.Status != "available" {
		return result("busy")
	}
	if !r.inspected(a, b.End) {
		return result("inspection")
	}
	if _, owed := r.balances(b.Renter); owed > 0 {
		return result("debt")
	}
	if reply := checkCredit(call, r.Renters[b.Renter].Buyer); reply.Code != "ok" {
		return reply
	}
	b.Picked, b.StartMeter = r.Today, a.Meter
	b.Status, a.Status = "out", "out"
	return result("ok")
}
