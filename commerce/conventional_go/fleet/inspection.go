package fleet

import "network/wire"

func (f *fleet) unload(item *cargo, t *trip, c wire.Command) wire.Result {
	if item.Status != "awaiting" {
		return result("conflict")
	}
	if c.Actor == t.Driver || c.Actor == t.Receiver {
		return result("forbidden")
	}
	if c.Units < 0 || c.Units > item.Units {
		return result("invalid")
	}
	dest := f.Terminals[f.Lanes[t.Lane].To]
	if dest.Unloaded[f.Today]+item.Units > dest.Capacity {
		return result("capacity")
	}
	dest.Unloaded[f.Today] += item.Units
	item.Discharge, item.Checker, item.Damaged = f.Today, c.Actor, c.Units
	if item.Kind == "cold" && f.climate(item.Trip).Excursions > 0 {
		item.Status = "quarantined"
	} else {
		item.inspect()
	}
	return result("ok")
}

func (item *cargo) test(t *trip, c wire.Command) wire.Result {
	if item.Status != "quarantined" {
		return result("conflict")
	}
	if c.Actor == item.Checker || c.Actor == t.Receiver || c.Actor == t.Driver {
		return result("forbidden")
	}
	if c.Kind != "salvage" && c.Kind != "destroy" {
		return result("invalid")
	}
	item.Tester, item.Decision = c.Actor, c.Kind
	item.inspect()
	return result("ok")
}

func (item *cargo) inspect() {
	if item.Decision != "destroy" {
		item.Accepted = item.Units - item.Damaged
	}
	item.Status = "inspected"
	if item.Accepted == 0 {
		item.Status = "lost"
	}
}
