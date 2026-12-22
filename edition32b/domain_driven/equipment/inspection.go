package equipment

import "network/decision"

func (r Register) ClearedThrough(a *Asset, end int) bool {
	return a.LastInspection+r.Classes[a.Class].Interval >= end
}

func (a *Asset) clear(day int) {
	a.Status, a.LastInspection = "available", day
}

func (a *Asset) Inspect(actor, kind string, day int) decision.Code {
	if a == nil {
		return decision.Missing
	}
	if a.Status != "available" {
		return decision.Conflict
	}
	if actor == a.Custodian {
		return decision.Forbidden
	}
	switch kind {
	case "clear":
		a.clear(day)
	case "fail":
		a.Status = "damaged"
	default:
		return decision.Invalid
	}
	return decision.OK
}

func (a *Asset) Release() int {
	a.Status = "out"
	return a.Meter
}

func (a *Asset) Receive(actor string, meter int) decision.Code {
	if actor != a.Custodian {
		return decision.Forbidden
	}
	if meter < a.Meter || meter > a.Meter+1000000 {
		return decision.Invalid
	}
	a.Meter, a.Status = meter, "awaiting"
	return decision.OK
}

func (r Register) Assess(a *Asset, actor, renter, kind string, damage, day int) decision.Code {
	if actor == a.Custodian || actor == renter {
		return decision.Forbidden
	}
	switch {
	case kind == "clear" && damage == 0:
		a.clear(day)
	case kind == "damage" && damage > 0 && damage <= r.Classes[a.Class].Cost:
		a.Status = "damaged"
	default:
		return decision.Invalid
	}
	return decision.OK
}
