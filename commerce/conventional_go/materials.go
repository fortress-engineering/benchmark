package main

import "network/wire"

type materialSlip struct {
	Job, Ingredient, Lot, Status string
	Units, Price                 int
}

func (p *plantState) issue(c wire.Command) wire.Result {
	if p.Slips[c.ID] != nil {
		return result("duplicate")
	}
	j := p.Jobs[c.Ref]
	if j == nil {
		return result("missing")
	}
	if j.Status != "planned" {
		return result("conflict")
	}
	n := j.Needs[c.Key]
	if n == nil {
		return result("missing")
	}
	if c.Units <= 0 || c.Amount < 1 || c.Amount > 100_000 {
		return result("invalid")
	}
	if c.Units > n.Required-n.Drawn {
		return result("excess")
	}
	n.Drawn += c.Units
	p.Slips[c.ID] = &materialSlip{Job: c.Ref, Ingredient: c.Key, Lot: c.Actor, Units: c.Units, Price: c.Amount, Status: "issued"}
	return result("ok")
}

func (p *plantState) material(c wire.Command, call wire.Call) wire.Result {
	m := p.Slips[c.ID]
	if m == nil {
		return result("missing")
	}
	j := p.Jobs[m.Job]
	s := p.Shifts[j.Shift]
	n := j.Needs[m.Ingredient]
	// Only this immutable slip can reserve or dispatch under its M~ key.
	// A replay after a lost acknowledgement may find the effect already applied.
	switch c.Op {
	case "input":
		return row(c.ID, m.Job, m.Ingredient, m.Units, m.Price, m.Lot, m.Status)
	case "secure":
		if m.Status != "issued" {
			return result("ok")
		}
		r := contact(call, "warehouse", wire.Command{Op: "reserve", ID: "M~" + c.ID, Site: s.Site, SKU: n.SKU, Units: m.Units})
		if r.Code != "ok" && r.Code != "duplicate" {
			return r
		}
		m.Status = "held"
	case "consume":
		if m.Status == "consumed" {
			return result("ok")
		}
		if m.Status != "held" {
			return result("conflict")
		}
		if p.Today < s.Day {
			return result("early")
		}
		r := contact(call, "warehouse", wire.Command{Op: "dispatch", ID: "M~" + c.ID})
		if r.Code != "ok" && r.Code != "conflict" {
			return r
		}
		m.Status = "consumed"
		n.Used += m.Units
		n.Actual += m.Units * m.Price
	}
	return result("ok")
}

func (p *plantState) store(id string, call wire.Call) wire.Result {
	j := p.Jobs[id]
	if j == nil {
		return result("missing")
	}
	if j.Status == "stocked" {
		return result("ok")
	}
	if j.Status != "released" {
		return result("conflict")
	}
	r := contact(call, "warehouse", wire.Command{
		Op: "receive", ID: "M~" + id, Site: p.Shifts[j.Shift].Site,
		SKU: p.Recipes[j.Recipe].SKU, Units: j.Good,
	})
	if r.Code != "ok" && r.Code != "duplicate" {
		return r
	}
	j.Status = "stocked"
	return result("ok")
}
