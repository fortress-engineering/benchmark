package main

import (
	"fmt"
	"network/wire"
)

type plantShift struct {
	Site, Team               string
	Day, Minutes, Free, Rate int
}

type productionJob struct {
	Recipe, Shift, Planner, Status       string
	Target, Due, Reserved, StandardLabor int
	Needs                                map[string]*materialNeed
	Stops                                []interruption
	ActualMinutes, Yield, FinishDay      int
	Signer                               string
	Good                                 int
	Entry                                string
}

type materialNeed struct {
	SKU                 string
	Required, Standard  int
	Drawn, Used, Actual int
}

func (p *plantState) roster(c wire.Command) wire.Result {
	s := p.Shifts[c.ID]
	if c.Op == "load" {
		if s == nil {
			return result("missing")
		}
		return row(c.ID, s.Site, s.Team, s.Day, s.Minutes, s.Free, s.Rate)
	}
	if s != nil {
		return result("duplicate")
	}
	if c.Day < p.Today || c.Day > lastPlantDay || c.Units <= 0 || c.Amount <= 0 {
		return result("invalid")
	}
	for _, other := range p.Shifts {
		if other.Day == c.Day && other.Team == c.Actor {
			return result("duplicate")
		}
	}
	p.Shifts[c.ID] = &plantShift{Site: c.Site, Team: c.Actor, Day: c.Day, Minutes: c.Units, Free: c.Units, Rate: c.Amount}
	return result("ok")
}

func (p *plantState) plan(c wire.Command) wire.Result {
	if p.Jobs[c.ID] != nil {
		return result("duplicate")
	}
	r := p.Recipes[c.Ref]
	if r == nil {
		return result("missing")
	}
	if r.Status != "active" {
		return result("conflict")
	}
	s := p.Shifts[c.Key]
	if s == nil {
		return result("missing")
	}
	if s.Day < p.Today {
		return result("late")
	}
	if c.Units < 1 || c.Units > 1000 || c.Day < s.Day || c.Day > lastPlantDay {
		return result("invalid")
	}
	minutes := r.Minutes * c.Units
	if minutes > s.Free {
		return result("capacity")
	}
	s.Free -= minutes
	p.Jobs[c.ID] = &productionJob{
		Recipe: c.Ref, Shift: c.Key, Planner: c.Actor, Status: "planned",
		Target: c.Units, Due: c.Day, Reserved: minutes, StandardLabor: minutes * s.Rate,
		Needs: p.requirements(r, c.Units),
	}
	return result("ok")
}

func (p *plantState) jobPlan(c wire.Command) wire.Result {
	j := p.Jobs[c.ID]
	if j == nil {
		return result("missing")
	}
	switch c.Op {
	case "sheet":
		if c.Version == 1 {
			return row(c.ID, j.Recipe, j.Shift, j.Target, j.Due, j.Planner, j.Status)
		}
		return row(c.ID, j.Recipe, j.Shift, j.Target, j.Due, j.Planner, j.Status, j.ActualMinutes, j.Yield, j.FinishDay)
	case "need":
		rows := make(map[string]string)
		for id, n := range j.Needs {
			rows[id] = fmt.Sprintf("%s:%d:%d:%d", n.SKU, n.Required, n.Drawn, n.Used)
		}
		return wire.Result{Code: "ok", Rows: rows}
	case "scrapplan":
		if j.Status != "planned" {
			return result("conflict")
		}
		for _, n := range j.Needs {
			if n.Drawn != 0 {
				return result("conflict")
			}
		}
		if c.Actor != j.Planner {
			return result("forbidden")
		}
		p.Shifts[j.Shift].Free += j.Reserved
		j.Status = "cancelled"
	}
	return result("ok")
}
