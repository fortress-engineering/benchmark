package main

import "network/wire"

const lastPlantDay = 365_000

type plantState struct {
	Today       int
	Recipes     map[string]*recipe
	Ingredients map[string]ingredient
	Shifts      map[string]*plantShift
	Jobs        map[string]*productionJob
	Slips       map[string]*materialSlip
	Samples     map[string]qualitySample
	Entries     map[string]factoryEntry
	Reports     map[string]factoryReport
}

func plant(previous []byte, c wire.Command, call wire.Call) ([]byte, wire.Result) {
	p := &plantState{
		Today:       1,
		Recipes:     make(map[string]*recipe),
		Ingredients: make(map[string]ingredient),
		Shifts:      make(map[string]*plantShift),
		Jobs:        make(map[string]*productionJob),
		Slips:       make(map[string]*materialSlip),
		Samples:     make(map[string]qualitySample),
		Entries:     make(map[string]factoryEntry),
		Reports:     make(map[string]factoryReport),
	}
	restore(previous, p)
	return commit(previous, p, p.execute(c, call))
}

func (p *plantState) execute(c wire.Command, call wire.Call) wire.Result {
	switch c.Op {
	case "advance":
		if c.Day <= p.Today || c.Day > lastPlantDay {
			return result("stale")
		}
		p.Today = c.Day
		return result("ok")
	case "recipe", "approve", "standard", "revision":
		return p.revision(c)
	case "ingredient":
		return p.addIngredient(c)
	case "shift", "load":
		return p.roster(c)
	case "plan":
		return p.plan(c)
	case "scrapplan", "sheet", "need":
		return p.jobPlan(c)
	case "slip":
		return p.issue(c)
	case "input", "secure", "consume":
		return p.material(c, call)
	case "sources", "trace":
		return p.trace(c)
	case "start", "pause", "resume", "disruption", "finish":
		return p.production(c)
	case "sample":
		return p.sample(c)
	case "verdict", "quality":
		return p.quality(c)
	case "store":
		return p.store(c.ID, call)
	case "variance":
		return p.variance(c.ID)
	case "post":
		return p.post(c)
	case "entry":
		return p.entry(c.ID)
	case "books", "report":
		return p.books(c)
	default:
		return result("unknown")
	}
}
