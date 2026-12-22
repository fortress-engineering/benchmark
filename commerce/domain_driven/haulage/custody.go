package haulage

import "network/decision"

type Consignment struct {
	SKU, Kind                          string
	Units, KgPerPiece, Price, Promised int
}
type Cargo struct {
	Consignment
	Status, Checker, Tester, Decision string
	Discharge, Damaged, Accepted      int
}

func (c *Cargo) Weight() int { return c.Units * c.KgPerPiece }

func (b Board) Book(id, trip string, goods Consignment) decision.Code {
	if _, exists := b.CargoTrip[id]; exists {
		return decision.Duplicate
	}
	j := b.Trips[trip]
	if j == nil {
		return decision.Missing
	}
	if j.Status != "planned" {
		return decision.Conflict
	}
	if goods.Kind != "dry" && goods.Kind != "cold" {
		return decision.Invalid
	}
	truck := b.Vehicles[j.Truck]
	if goods.Kind == "cold" && (!j.Cold || truck.Kind != "cold") {
		return "temperature"
	}
	if goods.Units < 1 || goods.Units > 10000 || goods.KgPerPiece < 1 || goods.KgPerPiece > 1000 ||
		goods.Price < 1 || goods.Price > 100000 || goods.Promised < j.Due || goods.Promised > 365000 {
		return decision.Invalid
	}
	c := &Cargo{Consignment: goods, Status: "booked"}
	if goods.Units > j.UnloadLimit || j.Weight()+c.Weight() > truck.Payload {
		return "capacity"
	}
	j.Manifest[id] = c
	b.CargoTrip[id] = trip
	return decision.OK
}

func (b Board) Lookup(id string) (*Journey, *Cargo) {
	trip, ok := b.CargoTrip[id]
	if !ok {
		return nil, nil
	}
	j := b.Trips[trip]
	return j, j.Manifest[id]
}
func (c *Cargo) Cancel() decision.Code {
	if c == nil {
		return decision.Missing
	}
	if c.Status != "booked" {
		return decision.Conflict
	}
	c.Status = "cancelled"
	return decision.OK
}
func (c *Cargo) Commit() decision.Code {
	if c == nil {
		return decision.Missing
	}
	if c.Status != "booked" && c.Status != "committed" {
		return decision.Conflict
	}
	c.Status = "committed"
	return decision.OK
}

type Stock interface {
	Reserve(id, site, sku string, units int) decision.Code
	Dispatch(id string) decision.Code
	Receive(id, site, sku string, units int) decision.Code
}

// A failed acknowledgement leaves the same irrevocable intent for retry.
func (c *Cargo) transfer(from, to string, perform func() decision.Code) decision.Code {
	if c == nil {
		return decision.Missing
	}
	if c.Status == to {
		return decision.OK
	}
	if c.Status != from {
		return decision.Conflict
	}
	if d := perform(); d != decision.OK {
		return d
	}
	c.Status = to
	return decision.OK
}
func (j *Journey) Reserve(id string, c *Cargo, s Stock) decision.Code {
	return c.transfer("committed", "held", func() decision.Code { return s.Reserve(id, j.Origin, c.SKU, c.Units) })
}
func (c *Cargo) Load(id string, s Stock) decision.Code {
	return c.transfer("held", "loaded", func() decision.Code { return s.Dispatch(id) })
}
func (j *Journey) Receive(id string, c *Cargo, s Stock) decision.Code {
	return c.transfer("inspected", "stocked", func() decision.Code { return s.Receive(id, j.Destination, c.SKU, c.Accepted) })
}

type Dock interface {
	Admit(day, pieces int) decision.Code
}

func (j *Journey) Unload(c *Cargo, checker string, damaged, today int, dock Dock) decision.Code {
	if c == nil {
		return decision.Missing
	}
	if c.Status != "awaiting" {
		return decision.Conflict
	}
	if checker == j.Driver || checker == j.Receiver {
		return decision.Forbidden
	}
	if damaged < 0 || damaged > c.Units {
		return decision.Invalid
	}
	if d := dock.Admit(today, c.Units); d != decision.OK {
		return d
	}
	c.Discharge, c.Checker, c.Damaged = today, checker, damaged
	if c.Kind == "cold" && j.Climate().Excursions > 0 {
		c.Status = "quarantined"
	} else {
		c.inspect()
	}
	return decision.OK
}
func (j *Journey) Test(c *Cargo, actor, decisionTaken string) decision.Code {
	if c == nil {
		return decision.Missing
	}
	if c.Status != "quarantined" {
		return decision.Conflict
	}
	if actor == j.Driver || actor == j.Receiver || actor == c.Checker {
		return decision.Forbidden
	}
	if decisionTaken != "salvage" && decisionTaken != "destroy" {
		return decision.Invalid
	}
	c.Decision, c.Tester = decisionTaken, actor
	c.inspect()
	return decision.OK
}
func (c *Cargo) inspect() {
	if c.Decision != "destroy" {
		c.Accepted = c.Units - c.Damaged
	}
	if c.Accepted == 0 {
		c.Status = "lost"
	} else {
		c.Status = "inspected"
	}
}
