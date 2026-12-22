package production

import "network/decision"

type Stock interface {
	Reserve(id, site, sku string, units int) decision.Code
	Dispatch(id string) decision.Code
	Receive(id, site, sku string, units int) decision.Code
}

type Need struct {
	SKU                             string
	Required, Standard, Drawn, Used int
}

type Slip struct {
	Ingredient, Lot, Status string
	Units, Price            int
}

func (f Floor) Issue(id, job, ingredient, lot string, units, price int) decision.Code {
	if _, exists := f.SlipJob[id]; exists {
		return decision.Duplicate
	}
	j := f.Jobs[job]
	if d := j.require("planned"); d != decision.OK {
		return d
	}
	n := j.Needs[ingredient]
	if n == nil {
		return decision.Missing
	}
	if units < 1 || price < 1 || price > 100000 {
		return decision.Invalid
	}
	if units > n.Required-n.Drawn {
		return "excess"
	}
	n.Drawn += units
	j.Slips[id] = &Slip{Ingredient: ingredient, Lot: lot, Units: units, Price: price, Status: "issued"}
	f.SlipJob[id] = job
	return decision.OK
}

func (f Floor) Secure(id string, stock Stock) decision.Code {
	job, ok := f.SlipJob[id]
	if !ok {
		return decision.Missing
	}
	j := f.Jobs[job]
	s := j.Slips[id]
	if s.Status == "held" || s.Status == "consumed" {
		return decision.OK
	}
	if d := stock.Reserve(id, j.Site, j.Needs[s.Ingredient].SKU, s.Units); d != decision.OK {
		return d
	}
	s.Status = "held"
	return decision.OK
}

func (f Floor) Consume(id string, today int, stock Stock) decision.Code {
	job, ok := f.SlipJob[id]
	if !ok {
		return decision.Missing
	}
	j := f.Jobs[job]
	s := j.Slips[id]
	if s.Status == "consumed" {
		return decision.OK
	}
	if s.Status != "held" {
		return decision.Conflict
	}
	if today < j.ShiftDay {
		return "early"
	}
	if d := stock.Dispatch(id); d != decision.OK {
		return d
	}
	s.Status = "consumed"
	j.Needs[s.Ingredient].Used += s.Units
	return decision.OK
}

func (j *Job) Store(id string, stock Stock) decision.Code {
	if j != nil && j.Status == "stocked" {
		return decision.OK
	}
	if d := j.require("released"); d != decision.OK {
		return d
	}
	if d := stock.Receive(id, j.Site, j.SKU, j.Inspection.Good); d != decision.OK {
		return d
	}
	j.Status = "stocked"
	return decision.OK
}

func (j *Job) Stocked() int {
	if j.Status == "stocked" {
		return j.Inspection.Good
	}
	return 0
}

// Sources and Trace follow actual dispatches only. Neither reservations
// nor the subsequent movement of pooled output establish provenance.
type Source struct {
	Lot, SKU string
	Units    int
}

func (j *Job) Sources() map[string]Source {
	out := map[string]Source{}
	for id, s := range j.Slips {
		if s.Status == "consumed" {
			out[id] = Source{Lot: s.Lot, SKU: j.Needs[s.Ingredient].SKU, Units: s.Units}
		}
	}
	return out
}

func (f Floor) Trace(lot string) map[string]int {
	byJob := map[string]int{}
	for id, j := range f.Jobs {
		for _, s := range j.Slips {
			if s.Status == "consumed" && s.Lot == lot {
				byJob[id] += s.Units
			}
		}
	}
	return byJob
}
