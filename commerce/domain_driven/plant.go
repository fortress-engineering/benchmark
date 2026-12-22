package main

import (
	"network/costing"
	"network/decision"
	"network/engineering"
	"network/production"
	"network/wire"
)

func init() { wire.Register("plant", plant) }

type factory struct {
	Today  int
	Design engineering.Catalog
	Floor  production.Floor
	Books  costing.Journal
}

func plant(previous []byte, c wire.Command, call wire.Call) ([]byte, wire.Result) {
	f := factory{Today: 1, Design: engineering.New(), Floor: production.New(), Books: costing.New()}
	restore(previous, &f)
	if r, ok := f.read(c); ok {
		return previous, r
	}
	d := f.execute(c, plantStock{gateway{call}})
	return commit(previous, &f, answer(d))
}

func (f *factory) execute(c wire.Command, stock production.Stock) decision.Code {
	id, ref, actor, today := c.ID, c.Ref, c.Actor, f.Today
	design, floor := f.Design, f.Floor
	job := floor.Jobs[id]
	switch c.Op {
	case "advance":
		if c.Day <= today || c.Day > 365000 {
			return "stale"
		}
		f.Today = c.Day
		return decision.OK
	case "recipe":
		return design.Draft(id, c.SKU, actor, c.Units)
	case "ingredient":
		return design.Add(id, ref, engineering.Component{SKU: c.SKU, Units: c.Units, Price: c.Amount, Shrinkage: c.Tax})
	case "approve":
		return design.Approve(id, actor)
	case "shift":
		return floor.Roster(id, c.Site, actor, c.Day, c.Units, c.Amount, today)
	case "plan":
		p := production.Plan{Recipe: ref, Shift: c.Key, Planner: actor, Target: c.Units, Due: c.Day}
		return floor.Schedule(id, p, design.Recipes[ref], today)
	case "scrapplan":
		return floor.Cancel(id, actor)
	case "slip":
		return floor.Issue(id, ref, c.Key, actor, c.Units, c.Amount)
	case "secure":
		return floor.Secure(id, stock)
	case "consume":
		return floor.Consume(id, today, stock)
	case "start":
		return job.Start(actor, today)
	case "pause":
		return job.Pause(actor, c.Kind, today)
	case "resume":
		return job.Resume(actor, today)
	case "finish":
		return job.Finish(actor, c.Units, c.Amount, today)
	case "sample":
		return floor.Sample(id, ref, production.Sample{Inspector: actor, Units: c.Units, Defects: c.Tax})
	case "verdict":
		return job.Verdict(actor)
	case "store":
		return job.Store(id, stock)
	case "post":
		return f.Books.Post(id, ref, actor, today, valuation(floor.Jobs[ref]))
	case "books":
		finished := map[string]*costing.Batch{}
		for key, j := range floor.Jobs {
			if j.Site == c.Site && j.FinishDay != 0 {
				finished[key] = valuation(j)
			}
		}
		return f.Books.Seal(id, c.Site, today, finished)
	}
	return decision.Unknown
}

// Translate work-order facts into costing inputs without sharing mutable
// recipe, slip, or inspection records with the journal.
func valuation(j *production.Job) *costing.Batch {
	if j == nil {
		return nil
	}
	b := &costing.Batch{
		Planner: j.Planner, Team: j.Team, Signer: j.Inspection.Signer,
		Reserved: j.Reserved, Minutes: j.ActualMinutes, Rate: j.Rate,
		Due: j.Due, Finished: j.FinishDay, Good: j.Inspection.Good,
		Waste: j.Status == "waste", Stocked: j.Status == "stocked",
	}
	for _, n := range j.Needs {
		b.StandardMaterials += n.Standard
	}
	for _, s := range j.Slips {
		if s.Status == "consumed" {
			b.Materials += s.Units * s.Price
		}
	}
	return b
}
