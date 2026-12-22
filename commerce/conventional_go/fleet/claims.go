package fleet

import "network/wire"

type claim struct {
	Cargo, Filer, Insurer, Status string
	Amount, Recovered             int
}

func (f *fleet) insurance(c wire.Command) wire.Result {
	existing := f.Claims[c.ID]
	if c.Op == "settle" {
		if existing == nil {
			return result("missing")
		}
		if existing.Status != "filed" {
			return result("conflict")
		}
		if existing.Filer == c.Actor {
			return result("forbidden")
		}
		if c.Amount < 0 || c.Amount > existing.Amount {
			return result("invalid")
		}
		existing.Insurer, existing.Recovered, existing.Status = c.Actor, c.Amount, "settled"
		return result("ok")
	}
	if existing != nil {
		return result("duplicate")
	}
	item := f.Cargo[c.Ref]
	if item == nil {
		return result("missing")
	}
	t := f.Trips[item.Trip]
	if t.Status != "complete" || item.Status == "cancelled" {
		return result("conflict")
	}
	if item.Claim != "" {
		return result("duplicate")
	}
	if c.Actor == t.Driver || c.Actor == t.Receiver {
		return result("forbidden")
	}
	if c.Amount < 0 || c.Amount > 1_000_000 {
		return result("invalid")
	}
	excess := item.loss().exposure() - c.Amount
	if excess <= 0 {
		return result("excluded")
	}
	if f.Today > item.Discharge+30 {
		return result("late")
	}
	item.Claim = c.ID
	f.Claims[c.ID] = &claim{Cargo: c.Ref, Filer: c.Actor, Status: "filed", Amount: excess}
	return result("ok")
}
