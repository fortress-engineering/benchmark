package main

import "network/wire"

type factoryEntry struct {
	Job, Actor                        string
	Day                               int
	Inventory, Loss, Materials, Labor int
}

type factoryReport struct {
	Site                                        string
	Day                                         int
	Inventory, Loss, Materials, Labor, Unposted int
}

func (p *plantState) post(c wire.Command) wire.Result {
	if _, ok := p.Entries[c.ID]; ok {
		return result("duplicate")
	}
	j := p.Jobs[c.Ref]
	if j == nil {
		return result("missing")
	}
	if j.Status != "waste" && j.Status != "stocked" {
		return result("conflict")
	}
	if j.Entry != "" {
		return result("duplicate")
	}
	if c.Actor == j.Planner || c.Actor == p.Shifts[j.Shift].Team || c.Actor == j.Signer {
		return result("forbidden")
	}
	cost := p.cost(j)
	entry := factoryEntry{Job: c.Ref, Actor: c.Actor, Day: p.Today, Materials: cost.Materials, Labor: cost.Labor}
	if j.Status == "waste" {
		entry.Loss = cost.Materials + cost.Labor
	} else {
		entry.Inventory = cost.Materials + cost.Labor
	}
	p.Entries[c.ID] = entry
	j.Entry = c.ID
	return result("ok")
}

func (p *plantState) entry(id string) wire.Result {
	e, ok := p.Entries[id]
	if !ok {
		return result("missing")
	}
	return row(id, e.Job, e.Day, e.Actor, e.Inventory, e.Loss, e.Materials, e.Labor)
}

func (p *plantState) books(c wire.Command) wire.Result {
	r, exists := p.Reports[c.ID]
	if c.Op == "report" {
		if !exists {
			return result("missing")
		}
		if c.Version == 1 {
			return row(c.ID, r.Site, r.Day, r.Inventory, r.Loss, r.Materials, r.Labor)
		}
		return row(c.ID, r.Site, r.Day, r.Inventory, r.Loss, r.Materials, r.Labor, r.Unposted)
	}
	if exists {
		return result("duplicate")
	}
	r = factoryReport{Site: c.Site, Day: p.Today}
	for _, j := range p.Jobs {
		if p.Shifts[j.Shift].Site != c.Site || j.FinishDay == 0 {
			continue
		}
		if j.Entry == "" {
			cost := p.cost(j)
			r.Unposted += cost.Materials + cost.Labor
			continue
		}
		e := p.Entries[j.Entry]
		r.Inventory += e.Inventory
		r.Loss += e.Loss
		r.Materials += e.Materials
		r.Labor += e.Labor
	}
	p.Reports[c.ID] = r
	return result("ok")
}
