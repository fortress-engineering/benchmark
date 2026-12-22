package hire

import (
	"network/decision"
	"network/equipment"
	"network/rentalaccounts"
)

type Booking struct {
	Asset, Tariff, Renter, Status string
	Period
	Security, Picked, StartingMeter, Returned int
}

func (b *Booking) Require(status string) decision.Code {
	if b == nil {
		return decision.Missing
	}
	if b.Status != status {
		return decision.Conflict
	}
	return decision.OK
}

// The desk coordinates holds with asset and account owners in a single local transaction.
type Desk struct {
	Calendar
	Register equipment.Register
	Accounts rentalaccounts.Accounts
}

func (d Desk) Book(id, asset, key, renter string, start, days, today int) decision.Code {
	if d.Bookings[id] != nil {
		return decision.Duplicate
	}
	a, t := d.Register.Assets[asset], d.Tariffs[key]
	if a == nil || t == nil || d.Accounts.Renters[renter] == nil {
		return decision.Missing
	}
	p := Period{start, start + days - 1}
	if start < today || !p.valid() {
		return decision.Invalid
	}
	if a.Status != "available" {
		return decision.Conflict
	}
	if a.Class != t.Class {
		return "mismatch"
	}
	b := &Booking{Asset: asset, Tariff: key, Renter: renter, Status: "reserved"}
	if code := d.secure(id, b, p); code != decision.OK {
		return code
	}
	d.Bookings[id] = b
	return decision.OK
}

func (d Desk) Extend(id string, days, today int) decision.Code {
	b := d.Bookings[id]
	if b == nil {
		return decision.Missing
	}
	if !b.active() {
		return decision.Conflict
	}
	if today > b.End {
		return "late"
	}
	p := Period{b.Start, b.End + days}
	if days <= 0 || !p.valid() {
		return decision.Invalid
	}
	return d.secure(id, b, p)
}

func (d Desk) secure(id string, b *Booking, p Period) decision.Code {
	if !d.Register.ClearedThrough(d.Register.Assets[b.Asset], p.End) {
		return "inspection"
	}
	if d.overlaps(b.Asset, id, p) {
		return "busy"
	}
	total := d.Tariffs[b.Tariff].Daily * p.Days()
	if code := d.Accounts.Hold(b.Renter, p.End, total-b.Security); code != decision.OK {
		return code
	}
	b.Period, b.Security = p, total
	return decision.OK
}

func (d Desk) Cancel(id, actor string) decision.Code {
	b := d.Bookings[id]
	if code := b.Require("reserved"); code != decision.OK {
		return code
	}
	if b.Renter != actor {
		return decision.Forbidden
	}
	d.Accounts.Renters[b.Renter].Release(b.Security)
	b.Status = "cancelled"
	return decision.OK
}
