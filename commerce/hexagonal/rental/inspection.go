package rental

import "network/application"

func (a *Asset) clear(day int) {
	a.LastInspection, a.Status = day, "available"
}

func (r *Register) inspected(a *Asset, end int) bool {
	return a.LastInspection+r.Classes[a.Class].Interval >= end
}

func (r *Register) Inspect(id, actor, kind string) application.Status {
	a := r.Assets[id]
	if a == nil {
		return application.Missing
	}
	if a.Status != "available" {
		return application.Conflict
	}
	if actor == a.Custodian {
		return application.Forbidden
	}
	switch kind {
	case "clear":
		a.clear(r.Today)
	case "fail":
		a.Status = "damaged"
	default:
		return application.Invalid
	}
	return application.OK
}

func (r *Register) Assess(id, actor, kind string, damage int) application.Status {
	b := r.Bookings[id]
	if b == nil {
		return application.Missing
	}
	if b.Status != "returned" {
		return application.Conflict
	}
	a := r.Assets[b.Asset]
	if actor == a.Custodian || actor == b.Renter {
		return application.Forbidden
	}
	switch {
	case kind == "clear" && damage == 0:
		a.clear(r.Today)
	case kind == "damage" && damage > 0 && damage <= r.Classes[a.Class].Cost:
		a.Status = "damaged"
	default:
		return application.Invalid
	}
	b.Invoice = r.Rates[b.Tariff].bill(b, actor, damage)
	r.Renters[b.Renter].apply(b.Security, b.Invoice)
	b.Status = "assessed"
	return application.OK
}
