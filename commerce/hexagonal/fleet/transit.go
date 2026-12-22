package fleet

import "network/application"

func (f *Fleet) Depart(id, actor string) application.Status {
	t := f.Trips[id]
	if s := t.require("planned"); s != application.OK {
		return s
	}
	if actor != t.Driver {
		return application.Forbidden
	}
	if f.Today < t.Planned {
		return "early"
	}
	if f.Lanes[t.Lane].Blocked {
		return "blocked"
	}
	if f.Trucks[t.Truck].Grounded {
		return "grounded"
	}
	for _, other := range f.Trips {
		if other.Status == "moving" && (other.Driver == t.Driver || other.Truck == t.Truck) {
			return "busy"
		}
	}
	if t.Weight == 0 {
		return "empty"
	}
	for _, key := range t.Manifest {
		if status := f.Cargo[key].Status; status != "loaded" && status != "cancelled" {
			return application.Waiting
		}
	}
	t.Status, t.Departed = "moving", f.Today
	return application.OK
}

func (f *Fleet) Arrive(id, actor string) application.Status {
	t := f.Trips[id]
	if s := t.require("moving"); s != application.OK {
		return s
	}
	if actor == t.Driver {
		return application.Forbidden
	}
	if f.Today < t.Departed+f.Lanes[t.Lane].Days {
		return "early"
	}
	for _, key := range t.Manifest {
		if c := f.Cargo[key]; c.Status == "loaded" && c.Kind == "cold" {
			climate, _ := f.Climate(id)
			if climate.Days != f.Today-t.Departed+1 {
				return "gap"
			}
			break
		}
	}
	t.Status, t.Receiver, t.Arrived = "arrived", actor, f.Today
	for _, key := range t.Manifest {
		if c := f.Cargo[key]; c.Status == "loaded" {
			c.Status = "awaiting"
		}
	}
	return application.OK
}

func (f *Fleet) Unload(id, actor string, damaged int) application.Status {
	c := f.Cargo[id]
	if s := c.require("awaiting"); s != application.OK {
		return s
	}
	t := f.Trips[c.Trip]
	if actor == t.Receiver || actor == t.Driver {
		return application.Forbidden
	}
	if damaged < 0 || damaged > c.Units {
		return application.Invalid
	}
	dest := f.Terminals[f.Lanes[t.Lane].Destination]
	if dest.Unloaded[f.Today]+c.Units > dest.Capacity {
		return "capacity"
	}
	dest.Unloaded[f.Today] += c.Units
	c.Discharge, c.Checker, c.Damaged = f.Today, actor, damaged
	if c.Kind == "cold" {
		if climate, _ := f.Climate(c.Trip); climate.Excursions > 0 {
			c.Status = "quarantined"
			return application.OK
		}
	}
	c.accept(c.Units - damaged)
	return application.OK
}

func (c *Cargo) accept(units int) {
	c.Accepted = units
	c.Status = "inspected"
	if units == 0 {
		c.Status = "lost"
	}
}
