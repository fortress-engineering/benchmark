// Package equipment owns serial custody, maintenance and capital recognition.
package equipment

import "network/decision"

type Class struct {
	SKU                           string
	Life, Cost, Interval, Salvage int
}

type Asset struct {
	Class, Site, Custodian, Status               string
	Requested, Commission, LastInspection, Meter int
	DisposalDay, Proceeds                        int
}

type Register struct {
	Classes    map[string]*Class
	Assets     map[string]*Asset
	Jobs       map[string]*Job
	Statements map[string]Capital
}

func New() Register {
	return Register{Classes: map[string]*Class{}, Assets: map[string]*Asset{}, Jobs: map[string]*Job{}, Statements: map[string]Capital{}}
}

func (r Register) Define(id string, c Class) decision.Code {
	if r.Classes[id] != nil {
		return decision.Duplicate
	}
	if c.Life < 1 || c.Life > 36500 || c.Cost < 1 || c.Cost > 1000000 || c.Interval < 1 || c.Interval > 3650 || c.Salvage < 0 || c.Salvage >= c.Cost {
		return decision.Invalid
	}
	r.Classes[id] = &c
	return decision.OK
}

func (r Register) Acquire(id, class, site, keeper string, day int) decision.Code {
	if r.Assets[id] != nil {
		return decision.Duplicate
	}
	if r.Classes[class] == nil {
		return decision.Missing
	}
	r.Assets[id] = &Asset{Class: class, Site: site, Custodian: keeper, Requested: day, Status: "requested"}
	return decision.OK
}

type Stock interface {
	Reserve(id, site, sku string, units int) decision.Code
	Dispatch(id string) decision.Code
}

func (r Register) Reserve(id string, stock Stock) decision.Code {
	a := r.Assets[id]
	if a == nil {
		return decision.Missing
	}
	if a.Status == "held" {
		return decision.OK
	}
	if a.Status != "requested" {
		return decision.Conflict
	}
	if d := stock.Reserve(id, a.Site, r.Classes[a.Class].SKU, 1); d != decision.OK {
		return d
	}
	a.Status = "held"
	return decision.OK
}

func (r Register) Commission(id string, day int, stock Stock) decision.Code {
	a := r.Assets[id]
	if a == nil {
		return decision.Missing
	}
	if a.Status == "available" {
		return decision.OK
	}
	if a.Status != "held" {
		return decision.Conflict
	}
	if d := stock.Dispatch(id); d != decision.OK {
		return d
	}
	a.Commission = day
	a.clear(day)
	return decision.OK
}

func (a *Asset) Retire(actor string, day, proceeds int, reserved bool) decision.Code {
	if a == nil {
		return decision.Missing
	}
	if a.Status != "available" && a.Status != "damaged" {
		return decision.Conflict
	}
	if a.Custodian == actor {
		return decision.Forbidden
	}
	if reserved {
		return "busy"
	}
	if proceeds < 0 || proceeds > 1000000 {
		return decision.Invalid
	}
	a.Status, a.DisposalDay, a.Proceeds = "disposed", day, proceeds
	return decision.OK
}
