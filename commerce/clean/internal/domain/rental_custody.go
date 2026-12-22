package domain

func (b Booking) CanPickUp(actor string, today int, a Asset, class AssetClass, w Renter) Fault {
	if b.Status != "reserved" {
		return Conflict
	}
	if actor != b.Renter {
		return Forbidden
	}
	if today < b.Start || today > b.End {
		return "window"
	}
	if a.Status != "available" {
		return "busy"
	}
	if !a.InspectedThrough(class, b.End) {
		return "inspection"
	}
	if w.Owed > 0 {
		return "debt"
	}
	return ""
}

func (b *Booking) PickUp(a *Asset, today int) {
	b.StartMeter, b.Picked = a.Meter, today
	a.Status, b.Status = "out", "out"
}

func (b *Booking) Return(a *Asset, actor string, meter, today int) Fault {
	if b.Status != "out" {
		return Conflict
	}
	if actor != a.Custodian {
		return Forbidden
	}
	if meter < b.StartMeter || meter > b.StartMeter+1_000_000 {
		return Invalid
	}
	b.Status, b.Returned = "returned", today
	a.Status, a.Meter = "awaiting", meter
	return ""
}

func (b *Booking) Assess(a *Asset, w *Renter, class AssetClass, rate RentalRate, actor, kind string, damage, today int) Fault {
	if b.Status != "returned" {
		return Conflict
	}
	if actor == a.Custodian || actor == b.Renter {
		return Forbidden
	}
	switch kind {
	case "clear":
		if damage != 0 {
			return Invalid
		}
		a.Status, a.LastInspection = "available", today
	case "damage":
		if damage < 1 || damage > class.Cost {
			return Invalid
		}
		a.Status = "damaged"
	default:
		return Invalid
	}
	b.Invoice = rate.Bill(*b, a.Meter, damage, actor)
	w.Apply(b.Security, b.Invoice)
	b.Status = "assessed"
	return ""
}
