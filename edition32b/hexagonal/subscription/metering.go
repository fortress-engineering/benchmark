package subscription

import "network/application"

type Reading struct {
	Contract                       string
	Cycle, Day, Original, Adjusted int
}

type Correction struct {
	Event, Actor string
	Delta        int
}

func (r *Register) Event(id, contract string, day, units int) application.Status {
	if prior := r.Events[id]; prior != nil {
		if prior.Contract == contract && prior.Day == day && prior.Original == units {
			return application.OK
		}
		return application.Conflict
	}
	c := r.Contracts[contract]
	if c == nil {
		return application.Missing
	}
	if c.Status != "active" {
		return application.Conflict
	}
	if day < c.Start || day > c.End || day > r.Today {
		return "window"
	}
	if units < 1 || units > 1_000_000 {
		return application.Invalid
	}
	if status := r.record(c, day, units); status != application.OK {
		return status
	}
	r.Events[id] = &Reading{Contract: contract, Cycle: c.Cycle, Day: day, Original: units, Adjusted: units}
	return application.OK
}

func (r *Register) Adjust(id, event, actor string, delta int) application.Status {
	if _, exists := r.Corrections[id]; exists {
		return application.Duplicate
	}
	e := r.Events[event]
	if e == nil {
		return application.Missing
	}
	c := r.Contracts[e.Contract]
	if c.Status != "active" || c.Cycle != e.Cycle {
		return application.Conflict
	}
	if actor == c.Owner {
		return application.Forbidden
	}
	if delta == 0 || delta < -1_000_000 || delta > 1_000_000 || e.Adjusted+delta < 0 {
		return application.Invalid
	}
	if status := r.record(c, e.Day, delta); status != application.OK {
		return status
	}
	e.Adjusted += delta
	r.Corrections[id] = Correction{Event: event, Actor: actor, Delta: delta}
	return application.OK
}

func (r *Register) record(c *Contract, day, delta int) application.Status {
	total := c.Units + delta
	if total > maxUsage {
		return "ceiling"
	}
	if _, status := r.Price(c.Plan, total); status != application.OK {
		return status
	}
	c.Daily[day] += delta
	c.Units = total
	return application.OK
}

func (r *Register) Estimate(id string) (Price, application.Status) {
	c := r.Contracts[id]
	if c == nil {
		return Price{}, application.Missing
	}
	if c.Cycle == 0 {
		return Price{}, application.Conflict
	}
	return r.Price(c.Plan, c.Units)
}
