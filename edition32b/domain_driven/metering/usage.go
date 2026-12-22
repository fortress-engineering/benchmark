package metering

import "network/decision"

type Cycle struct {
	Number, Start, End, Units int
	Daily                     map[int]int
}

type Reading struct {
	Contract                       string
	Cycle, Day, Original, Adjusted int
}
type Correction struct {
	Event, Actor string
	Delta        int
}

func (r Register) Event(id, contract string, day, units, today int) decision.Code {
	if e := r.Readings[id]; e != nil {
		if e.Contract == contract && e.Day == day && e.Original == units {
			return decision.OK
		}
		return decision.Conflict
	}
	c := r.Contracts[contract]
	if d := c.require("active"); d != decision.OK {
		return d
	}
	if day < c.Start || day > c.End || day > today {
		return "window"
	}
	if units < 1 || units > 1_000_000 {
		return decision.Invalid
	}
	if d := c.record(day, units, r.Catalog.Plans[c.Plan].Rates); d != decision.OK {
		return d
	}
	r.Readings[id] = &Reading{Contract: contract, Cycle: c.Number, Day: day, Original: units, Adjusted: units}
	return decision.OK
}

func (r Register) Adjust(id, event, actor string, delta int) decision.Code {
	if _, ok := r.Corrections[id]; ok {
		return decision.Duplicate
	}
	e := r.Readings[event]
	if e == nil {
		return decision.Missing
	}
	c := r.Contracts[e.Contract]
	if c.Status != "active" || c.Number != e.Cycle {
		return decision.Conflict
	}
	if actor == c.Owner {
		return decision.Forbidden
	}
	if delta == 0 || delta < -1_000_000 || delta > 1_000_000 || e.Adjusted+delta < 0 {
		return decision.Invalid
	}
	if d := c.record(e.Day, delta, r.Catalog.Plans[c.Plan].Rates); d != decision.OK {
		return d
	}
	e.Adjusted += delta
	r.Corrections[id] = Correction{event, actor, delta}
	return decision.OK
}

func (c *Cycle) record(day, delta int, r Rates) decision.Code {
	if !r.fits(c.Units + delta) {
		return "ceiling"
	}
	c.Units += delta
	c.Daily[day] += delta
	return decision.OK
}

func (r Register) Estimate(id string) (Price, decision.Code) {
	c := r.Contracts[id]
	if c == nil {
		return Price{}, decision.Missing
	}
	if c.Number == 0 {
		return Price{}, decision.Conflict
	}
	return r.Catalog.Plans[c.Plan].Price(c.Units)
}

// Statement captures final quantities and the sealed tariff. A renewal
// creates a fresh daily meter and can never edit this closed cycle.
type Statement struct {
	Contract, Owner, Plan string
	Cycle
	Rates Rates
	Price Price
}

func (r Register) Bill(id, invoice string, today int) (Statement, decision.Code) {
	c := r.Contracts[id]
	if d := c.require("active"); d != decision.OK {
		return Statement{}, d
	}
	if today <= c.End {
		return Statement{}, "early"
	}
	rates := r.Catalog.Plans[c.Plan].Rates
	statement := Statement{Contract: id, Owner: c.Owner, Plan: c.Plan, Cycle: c.Cycle, Rates: rates, Price: rates.charge(c.Units)}
	c.LastInvoice, c.Status = invoice, "paused"
	if c.Stop {
		c.Status = "ended"
	}
	return statement, decision.OK
}

func (s Statement) VariableThrough(day int) int {
	units := 0
	for date, n := range s.Daily {
		if date <= day {
			units += n
		}
	}
	return s.Rates.charge(units).Variable
}
