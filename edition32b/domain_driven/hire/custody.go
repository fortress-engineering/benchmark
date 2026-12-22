package hire

import (
	"network/decision"
	"network/rentalaccounts"
)

func (d Desk) Pickup(id, actor string, today int, credit rentalaccounts.Credit) decision.Code {
	b := d.Bookings[id]
	if code := b.Require("reserved"); code != decision.OK {
		return code
	}
	if actor != b.Renter {
		return decision.Forbidden
	}
	if today < b.Start || today > b.End {
		return "window"
	}
	a := d.Register.Assets[b.Asset]
	if a.Status != "available" {
		return "busy"
	}
	if !d.Register.ClearedThrough(a, b.End) {
		return "inspection"
	}
	if code := d.Accounts.Verify(b.Renter, credit); code != decision.OK {
		return code
	}
	b.StartingMeter, b.Picked, b.Status = a.Release(), today, "out"
	return decision.OK
}

func (d Desk) Return(id, actor string, meter, today int) decision.Code {
	b := d.Bookings[id]
	if code := b.Require("out"); code != decision.OK {
		return code
	}
	if code := d.Register.Assets[b.Asset].Receive(actor, meter); code != decision.OK {
		return code
	}
	b.Status, b.Returned = "returned", today
	return decision.OK
}

func (d Desk) Assess(id, actor, kind string, damage, today int) decision.Code {
	b := d.Bookings[id]
	if code := b.Require("returned"); code != decision.OK {
		return code
	}
	a := d.Register.Assets[b.Asset]
	if code := d.Register.Assess(a, actor, b.Renter, kind, damage, today); code != decision.OK {
		return code
	}
	charges := d.Tariffs[b.Tariff].bill(b, a.Meter, damage)
	d.Accounts.Issue(id, b.Renter, b.Asset, b.Returned, b.Security, charges)
	b.Status = "assessed"
	return decision.OK
}
