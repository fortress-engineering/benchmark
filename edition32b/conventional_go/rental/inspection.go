package rental

import "network/wire"

func (r *registry) inspected(a *asset, end int) bool {
	return a.LastInspection+r.Classes[a.Class].Interval >= end
}

func (a *asset) clearInspection(today int) {
	a.Status, a.LastInspection = "available", today
}

func (a *asset) inspect(c wire.Command, today int) wire.Result {
	if a.Status != "available" {
		return result("conflict")
	}
	if c.Actor == a.Custodian {
		return result("forbidden")
	}
	switch c.Kind {
	case "clear":
		a.clearInspection(today)
	case "fail":
		a.Status = "damaged"
	default:
		return result("invalid")
	}
	return result("ok")
}

func (r *registry) takeBack(b *booking, c wire.Command) wire.Result {
	if b.Status != "out" {
		return result("conflict")
	}
	a := r.Assets[b.Asset]
	if c.Actor != a.Custodian {
		return result("forbidden")
	}
	if c.Units < b.StartMeter || c.Units > b.StartMeter+1_000_000 {
		return result("invalid")
	}
	a.Meter, a.Status = c.Units, "awaiting"
	b.Returned, b.Status = r.Today, "returned"
	return result("ok")
}

func (r *registry) assess(b *booking, c wire.Command) wire.Result {
	if b.Status != "returned" {
		return result("conflict")
	}
	a := r.Assets[b.Asset]
	if c.Actor == a.Custodian || c.Actor == b.Renter {
		return result("forbidden")
	}
	switch c.Kind {
	case "clear":
		if c.Amount != 0 {
			return result("invalid")
		}
		a.clearInspection(r.Today)
	case "damage":
		if c.Amount <= 0 || c.Amount > r.Classes[a.Class].Cost {
			return result("invalid")
		}
		a.Status = "damaged"
	default:
		return result("invalid")
	}
	b.Invoice = b.bill(r.Rates[b.Tariff], a.Meter, c.Amount)
	r.Renters[b.Renter].Escrow -= b.Invoice.Applied
	b.Status = "assessed"
	return result("ok")
}
