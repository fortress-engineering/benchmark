package rental

import "network/application"

type Booking struct {
	Asset, Tariff, Renter string
	Slot
	Security, Picked, Returned, StartMeter, EndMeter int
	Invoice                                          *Invoice
}

func (r *Register) secure(id string, b *Booking, days int) application.Status {
	end := b.End + days
	if !r.inspected(r.Assets[b.Asset], end) {
		return "inspection"
	}
	if r.overlaps(b.Asset, id, b.Start, end) {
		return "busy"
	}
	extra := days * r.Rates[b.Tariff].Daily
	if s := r.Renters[b.Renter].secure(end, extra); s != application.OK {
		return s
	}
	b.End = end
	b.Security += extra
	return application.OK
}

func (r *Register) Book(id, asset, tariff, renter string, start, days int) application.Status {
	if r.Bookings[id] != nil {
		return application.Duplicate
	}
	a, t := r.Assets[asset], r.Rates[tariff]
	if a == nil || t == nil || r.Renters[renter] == nil {
		return application.Missing
	}
	if !r.valid(start, days) {
		return application.Invalid
	}
	if a.Status != "available" {
		return application.Conflict
	}
	if a.Class != t.Class {
		return "mismatch"
	}
	b := &Booking{Asset: asset, Tariff: tariff, Renter: renter, Slot: Slot{start, start - 1, "reserved"}}
	if s := r.secure(id, b, days); s != application.OK {
		return s
	}
	r.Bookings[id] = b
	return application.OK
}

func (r *Register) Extend(id string, days int) application.Status {
	b := r.Bookings[id]
	if b == nil {
		return application.Missing
	}
	if b.Status != "reserved" && b.Status != "out" {
		return application.Conflict
	}
	if r.Today > b.End {
		return "late"
	}
	if days <= 0 || b.End+days-b.Start+1 > 365 || b.End+days > lastDay {
		return application.Invalid
	}
	return r.secure(id, b, days)
}

func (r *Register) Cancel(id, actor string) application.Status {
	b := r.Bookings[id]
	if b == nil {
		return application.Missing
	}
	if b.Status != "reserved" {
		return application.Conflict
	}
	if b.Renter != actor {
		return application.Forbidden
	}
	r.Renters[b.Renter].Held -= b.Security
	b.Status = "cancelled"
	return application.OK
}
