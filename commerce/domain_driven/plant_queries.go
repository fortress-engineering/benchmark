package main

import (
	"fmt"
	"network/decision"
	"network/wire"
)

func (f factory) read(c wire.Command) (wire.Result, bool) {
	id := c.ID
	j := f.Floor.Jobs[id]
	switch c.Op {
	case "standard":
		bill, d := f.Design.Recipes[id].Standard(c.Units)
		if d != decision.OK {
			return answer(d), true
		}
		rows := map[string]string{}
		for key, n := range bill {
			rows[key] = fmt.Sprintf("%s:%d:%d", n.SKU, n.Required, n.Cost)
		}
		return wire.Result{Code: "ok", Rows: rows}, true
	case "revision":
		if r := f.Design.Recipes[id]; r != nil {
			return row(id, "%s:%d:%s:%s:%s", r.SKU, r.Minutes, r.Author, optional(r.Approver), r.Status), true
		}
	case "load":
		if s := f.Floor.Shifts[id]; s != nil {
			return row(id, "%s:%s:%d:%d:%d:%d", s.Site, s.Team, s.Day, s.Minutes, s.Free, s.Rate), true
		}
	case "sheet":
		if j != nil {
			base := fmt.Sprintf("%s:%s:%d:%d:%s:%s", j.Recipe, j.Shift, j.Target, j.Due, j.Planner, j.Status)
			if c.Version == 1 {
				return row(id, "%s", base), true
			}
			return row(id, "%s:%d:%d:%d", base, j.ActualMinutes, j.Yield, j.FinishDay), true
		}
	case "need":
		if j != nil {
			rows := map[string]string{}
			for key, n := range j.Needs {
				rows[key] = fmt.Sprintf("%s:%d:%d:%d", n.SKU, n.Required, n.Drawn, n.Used)
			}
			return wire.Result{Code: "ok", Rows: rows}, true
		}
	case "input":
		if ref, ok := f.Floor.SlipJob[id]; ok {
			s := f.Floor.Jobs[ref].Slips[id]
			return row(id, "%s:%s:%d:%d:%s:%s", ref, s.Ingredient, s.Units, s.Price, s.Lot, s.Status), true
		}
	case "disruption":
		if j != nil {
			s := j.Stops
			return row(id, "%d:%d:%d:%d", s.Tool, s.Safety, s.Power, s.Days(f.Today)), true
		}
	case "quality":
		if j != nil {
			q := j.Inspection
			return row(id, "%d:%d:%s:%d:%d", q.Tested, q.Defects, optional(q.Signer), q.Good, j.Stocked()), true
		}
	case "trace":
		rows := map[string]string{}
		for key, units := range f.Floor.Trace(id) {
			job := f.Floor.Jobs[key]
			rows[key] = fmt.Sprintf("%s:%d:%s:%d:%d", job.SKU, units, job.Status, job.Inspection.Good, job.Stocked())
		}
		return wire.Result{Code: "ok", Rows: rows}, true
	case "sources":
		if j != nil {
			rows := map[string]string{}
			for key, s := range j.Sources() {
				rows[key] = fmt.Sprintf("%s:%s:%d", s.Lot, s.SKU, s.Units)
			}
			return wire.Result{Code: "ok", Rows: rows}, true
		}
	case "variance":
		if j != nil {
			if j.FinishDay == 0 {
				return answer(decision.Conflict), true
			}
			v := valuation(j).Variance()
			return row(id, "%d:%d:%d:%d:%d:%d:%d:%d", v.Standard, v.MaterialDelta, v.LaborDelta, v.Actual, v.UnitCost, v.Remainder, v.Loss, v.LateDays), true
		}
	case "entry":
		if e, ok := f.Books.Entries[id]; ok {
			return row(id, "%s:%d:%s:%d:%d:%d:%d", e.Job, e.Day, e.Actor, e.Inventory, e.Loss, e.Materials, e.Labor), true
		}
	case "report":
		if s, ok := f.Books.Statements[id]; ok {
			base := fmt.Sprintf("%s:%d:%d:%d:%d:%d", s.Site, s.Day, s.Inventory, s.Loss, s.Materials, s.Labor)
			if c.Version == 1 {
				return row(id, "%s", base), true
			}
			return row(id, "%s:%d", base, s.Unposted), true
		}
	default:
		return wire.Result{}, false
	}
	return answer(decision.Missing), true
}
