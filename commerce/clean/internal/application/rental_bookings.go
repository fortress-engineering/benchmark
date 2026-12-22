package application

import "network/internal/domain"

func (r *Rental) find(c Command) Result {
	rate := r.Rates[c.Ref]
	if rate == nil {
		return outcome(missing)
	}
	period := domain.RentalPeriod{Start: c.Day, End: c.Day + c.Units - 1}
	if !period.Valid(r.Today) {
		return outcome(domain.Invalid)
	}
	busy := r.Bookings.Busy(period, "")
	best := domain.RentalOption{End: period.End, Security: period.Days() * rate.Daily}
	for id, a := range r.Assets {
		if a.Status != "available" || a.Site != c.Site || a.Class != rate.Class || busy[id] {
			continue
		}
		if a.InspectedThrough(*r.Classes[a.Class], period.End) && best.Prefer(id, *a) {
			best.Asset, best.Meter, best.Commission = id, a.Meter, a.Commission
		}
	}
	if best.Asset == "" {
		return outcome("empty")
	}
	return read(c.Ref, &best)
}

func (r *Rental) plan(c RentalCommand) domain.Fault {
	b := r.Bookings[c.ID]
	var period domain.RentalPeriod
	switch c.Op {
	case "rate":
		if r.Rates[c.ID] != nil {
			return duplicate
		}
		if r.Classes[c.Ref] == nil {
			return missing
		}
		rate := &domain.RentalRate{Class: c.Ref, Daily: c.Amount, Included: c.Units, Excess: c.Tax}
		if !rate.Valid() {
			return domain.Invalid
		}
		r.Rates[c.ID] = rate
		return ""
	case "book":
		if b != nil {
			return duplicate
		}
		a, rate := r.Assets[c.Ref], r.Rates[c.Key]
		if a == nil || rate == nil || r.Renters[c.Actor] == nil {
			return missing
		}
		period = domain.RentalPeriod{Start: c.Day, End: c.Day + c.Units - 1}
		if !period.Valid(r.Today) {
			return domain.Invalid
		}
		if a.Status != "available" {
			return domain.Conflict
		}
		if a.Class != rate.Class {
			return "mismatch"
		}
		b = &domain.Booking{Asset: c.Ref, Tariff: c.Key, Renter: c.Actor, Status: "reserved"}
	case "extend":
		if b == nil {
			return missing
		}
		if b.Status != "reserved" && b.Status != "out" {
			return domain.Conflict
		}
		if r.Today > b.End {
			return "late"
		}
		period = b.RentalPeriod
		period.End += c.Units
		if c.Units < 1 || !period.Valid(b.Start) {
			return domain.Invalid
		}
	case "cancel":
		if b == nil {
			return missing
		}
		return b.Cancel(c.Actor, r.Renters[b.Renter])
	}
	a := r.Assets[b.Asset]
	return r.Bookings.Secure(c.ID, b, period, *a, *r.Classes[a.Class], *r.Rates[b.Tariff], r.Renters[b.Renter])
}

func (r *Rental) custody(c Command, p RentalCredit) domain.Fault {
	b := r.Bookings[c.ID]
	if b == nil {
		return missing
	}
	a, w := r.Assets[b.Asset], r.Renters[b.Renter]
	class := r.Classes[a.Class]
	switch c.Op {
	case "pickup":
		if f := b.CanPickUp(c.Actor, r.Today, *a, *class, *w); f != "" {
			return f
		}
		if f := checkRentalCredit(p, w.Buyer); f != "" {
			return f
		}
		b.PickUp(a, r.Today)
		return ""
	case "return":
		return b.Return(a, c.Actor, c.Units, r.Today)
	default:
		return b.Assess(a, w, *class, *r.Rates[b.Tariff], c.Actor, c.Kind, c.Amount, r.Today)
	}
}
