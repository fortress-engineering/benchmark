package host

import (
	"fmt"

	"network/application"
	"network/plant"
	"network/wire"
)

func plantView(f *plant.Factory, c wire.Command) wire.Result {
	id := c.ID
	switch c.Op {
	case "standard":
		lines, status := f.Standard(id, c.Units)
		if status != application.OK {
			return reply(status)
		}
		rows := make(map[string]string)
		for key, n := range lines {
			rows[key] = fmt.Sprintf("%s:%d:%d", n.SKU, n.Required, n.Cost)
		}
		return wire.Result{Code: "ok", Rows: rows}
	case "revision":
		if r := f.Recipes[id]; r != nil {
			return row(id, r.SKU, r.Minutes, r.Author, r.Approver, r.Status)
		}
	case "load":
		if s := f.Shifts[id]; s != nil {
			return row(id, s.Site, s.Team, s.Day, s.Minutes, s.Free, s.Rate)
		}
	case "sheet":
		if j := f.Jobs[id]; j != nil {
			fields := []any{j.Recipe, j.Shift, j.Target, j.Due, j.Planner, j.Status}
			if c.Version != 1 {
				fields = append(fields, j.ActualMinutes, j.Yield, j.FinishDay)
			}
			return row(id, fields...)
		}
	case "need":
		if j := f.Jobs[id]; j != nil {
			rows := make(map[string]string)
			for key, n := range j.Needs {
				rows[key] = fmt.Sprintf("%s:%d:%d:%d", n.SKU, n.Required, n.Drawn, n.Used)
			}
			return wire.Result{Code: "ok", Rows: rows}
		}
	case "input":
		if s := f.Slips[id]; s != nil {
			return row(id, s.Job, s.Ingredient, s.Units, s.UnitPrice, s.Lot, s.Status)
		}
	case "disruption":
		if j := f.Jobs[id]; j != nil {
			d := j.Stops
			return row(id, d.Tool, d.Safety, d.Power, d.Days(f.Today))
		}
	case "quality":
		if j := f.Jobs[id]; j != nil {
			q := j.Quality
			return row(id, q.Tested, q.Defects, q.Signer, q.Good, q.Stocked)
		}
	case "trace":
		rows := make(map[string]string)
		for key, a := range f.Trace(id) {
			rows[key] = fmt.Sprintf("%s:%d:%s:%d:%d", a.Output, a.Quantity, a.Status, a.Good, a.Stocked)
		}
		return wire.Result{Code: "ok", Rows: rows}
	case "sources":
		sources, status := f.Sources(id)
		if status != application.OK {
			return reply(status)
		}
		rows := make(map[string]string)
		for key, src := range sources {
			rows[key] = fmt.Sprintf("%s:%s:%d", src.Lot, src.SKU, src.Units)
		}
		return wire.Result{Code: "ok", Rows: rows}
	case "variance":
		v, status := f.Variance(id)
		if status != application.OK {
			return reply(status)
		}
		return row(id, v.Standard, v.MaterialDelta, v.LaborDelta, v.Actual, v.UnitCost, v.Remainder, v.Loss, v.LateDays)
	case "entry":
		if e, ok := f.Journal[id]; ok {
			return row(id, e.Job, e.Day, e.Actor, e.Inventory, e.Loss, e.Materials, e.Labor)
		}
	case "report":
		if r, ok := f.Statements[id]; ok {
			fields := []any{r.Site, r.Day, r.Inventory, r.Loss, r.Materials, r.Labor}
			if c.Version != 1 {
				fields = append(fields, r.Unposted)
			}
			return row(id, fields...)
		}
	}
	return reply(application.Missing)
}
