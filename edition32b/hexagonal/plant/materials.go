package plant

import "network/application"

// Stockroom implements recoverable warehouse effects. The slip and job
// identifiers denote immutable commitments, even across interrupted calls.
type Stockroom interface {
	Reserve(slip, site, sku string, units int) application.Status
	Dispatch(slip string) application.Status
	Receive(job, site, sku string, units int) application.Status
}

type Slip struct {
	Job, Ingredient, Lot, Status string
	Units, UnitPrice             int
}

func (f *Factory) Issue(id, job, ingredient string, units, price int, lot string) application.Status {
	if f.Slips[id] != nil {
		return application.Duplicate
	}
	j := f.Jobs[job]
	if s := j.require("planned"); s != application.OK {
		return s
	}
	n := j.Needs[ingredient]
	if n == nil {
		return application.Missing
	}
	if units <= 0 || price < 1 || price > 100000 {
		return application.Invalid
	}
	if units > n.Required-n.Drawn {
		return "excess"
	}
	n.Drawn += units
	f.Slips[id] = &Slip{Job: job, Ingredient: ingredient, Units: units, UnitPrice: price, Lot: lot, Status: "issued"}
	return application.OK
}

func (f *Factory) Secure(id string, stock Stockroom) application.Status {
	slip := f.Slips[id]
	if slip == nil {
		return application.Missing
	}
	if slip.Status == "held" || slip.Status == "consumed" {
		return application.OK
	}
	j := f.Jobs[slip.Job]
	status := stock.Reserve(id, f.Shifts[j.Shift].Site, j.Needs[slip.Ingredient].SKU, slip.Units)
	if status == application.OK {
		slip.Status = "held"
	}
	return status
}

func (f *Factory) Consume(id string, stock Stockroom) application.Status {
	slip := f.Slips[id]
	if slip == nil {
		return application.Missing
	}
	if slip.Status == "consumed" {
		return application.OK
	}
	if slip.Status != "held" {
		return application.Conflict
	}
	j := f.Jobs[slip.Job]
	if f.Today < f.Shifts[j.Shift].Day {
		return "early"
	}
	if status := stock.Dispatch(id); status != application.OK {
		return status
	}
	slip.Status = "consumed"
	j.Needs[slip.Ingredient].Used += slip.Units
	j.MaterialCost += slip.Units * slip.UnitPrice
	return application.OK
}

func (f *Factory) Store(id string, stock Stockroom) application.Status {
	j := f.Jobs[id]
	if j == nil {
		return application.Missing
	}
	if j.Status == "stocked" {
		return application.OK
	}
	if j.Status != "released" {
		return application.Conflict
	}
	status := stock.Receive(id, f.Shifts[j.Shift].Site, f.Recipes[j.Recipe].SKU, j.Quality.Good)
	if status == application.OK {
		j.Status = "stocked"
		j.Quality.Stocked = j.Quality.Good
	}
	return status
}
