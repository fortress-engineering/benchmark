package fleet

import "network/application"

// Warehouse effects refer to the same immutable cargo across retries.
// Implementations acknowledge an already completed effect as success.
type Warehouse interface {
	Reserve(cargo, site, sku string, units int) application.Status
	Dispatch(cargo string) application.Status
	Receive(cargo, site, sku string, units int) application.Status
}

type Cargo struct {
	Trip, SKU, Kind, Status        string
	Units, Weight, Value, Promised int
	Damaged, Accepted, Discharge   int
	Checker, Decision, Tester      string
	Freight                        int
	Claim                          string
}

func (c *Cargo) require(status string) application.Status {
	if c == nil {
		return application.Missing
	}
	if c.Status != status {
		return application.Conflict
	}
	return application.OK
}

func (f *Fleet) Book(id, trip, sku, kind string, units, kg, value, promised int) application.Status {
	if f.Cargo[id] != nil {
		return application.Duplicate
	}
	t := f.Trips[trip]
	if s := t.require("planned"); s != application.OK {
		return s
	}
	if !validKind(kind) {
		return application.Invalid
	}
	l, v := f.Lanes[t.Lane], f.Trucks[t.Truck]
	dest := f.Terminals[l.Destination]
	if kind == "cold" && (v.Kind != "cold" || dest.Kind != "cold" || f.Terminals[l.Origin].Kind != "cold") {
		return "temperature"
	}
	if units < 1 || units > 10000 || kg < 1 || kg > 1000 || value < 1 || value > 100000 || promised < t.Due || promised > lastDay {
		return application.Invalid
	}
	weight := units * kg
	if units > dest.Capacity || t.Weight+weight > v.Capacity {
		return "capacity"
	}
	t.Manifest = append(t.Manifest, id)
	t.Weight += weight
	f.Cargo[id] = &Cargo{Trip: trip, SKU: sku, Kind: kind, Status: "booked", Units: units, Weight: weight, Value: value, Promised: promised}
	return application.OK
}

func (f *Fleet) Cancel(id string) application.Status {
	c := f.Cargo[id]
	if s := c.require("booked"); s != application.OK {
		return s
	}
	f.Trips[c.Trip].Weight -= c.Weight
	c.Status = "cancelled"
	return application.OK
}

func (f *Fleet) Commit(id string) application.Status {
	c := f.Cargo[id]
	if c != nil && c.Status == "committed" {
		return application.OK
	}
	if s := c.require("booked"); s != application.OK {
		return s
	}
	c.Status = "committed"
	return application.OK
}

func (f *Fleet) Reserve(id string, w Warehouse) application.Status {
	c := f.Cargo[id]
	if c != nil && c.Status == "held" {
		return application.OK
	}
	if s := c.require("committed"); s != application.OK {
		return s
	}
	origin := f.Lanes[f.Trips[c.Trip].Lane].Origin
	if s := w.Reserve(id, origin, c.SKU, c.Units); s != application.OK {
		return s
	}
	c.Status = "held"
	return application.OK
}

func (f *Fleet) Load(id string, w Warehouse) application.Status {
	c := f.Cargo[id]
	if c != nil && c.Status == "loaded" {
		return application.OK
	}
	if s := c.require("held"); s != application.OK {
		return s
	}
	if s := w.Dispatch(id); s != application.OK {
		return s
	}
	c.Status = "loaded"
	return application.OK
}

func (f *Fleet) Receive(id string, w Warehouse) application.Status {
	c := f.Cargo[id]
	if c != nil && c.Status == "stocked" {
		return application.OK
	}
	if s := c.require("inspected"); s != application.OK {
		return s
	}
	dest := f.Lanes[f.Trips[c.Trip].Lane].Destination
	if s := w.Receive(id, dest, c.SKU, c.Accepted); s != application.OK {
		return s
	}
	c.Status = "stocked"
	return application.OK
}
