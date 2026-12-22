package projects

import (
	"fmt"
	"network/group/projects/internal/application"
	"network/wire"
	"strconv"
)

func assetCommand(r *application.Register, c wire.Command, p peers) wire.Result {
	switch c.Op {
	case "acquire":
		return result(r.Acquire(c.ID, c.Ref, c.Actor, p))
	case "component":
		return result(r.Component(c.ID, c.Ref, c.Amount, c.Tax, c.Units))
	case "remove":
		return result(r.Remove(c.ID))
	case "activate":
		return result(r.Activate(c.ID, c.Actor, c.Key, p))
	case "charge":
		return result(r.Charge(c.ID))
	case "undo":
		return result(r.Undo(c.ID, c.Actor))
	case "close":
		return result(r.Close(c.ID))
	case "assess":
		return result(r.Assess(c.ID, c.Ref, c.Actor, c.Amount, c.Units))
	case "decide":
		return result(r.Decide(c.ID, c.Actor, c.Kind))
	case "dispose":
		return result(r.Dispose(c.ID, c.Actor, c.Amount))
	default:
		return assetRead(r, c)
	}
}

func assetRead(r *application.Register, c wire.Command) wire.Result {
	id := c.ID
	switch c.Op {
	case "current":
		return row("month", "%d", r.Month)
	case "register":
		a := r.Assets[id]
		if a == nil {
			return result("missing")
		}
		return row(id, "%s:%s:%s:%d:%s:%s:%d", a.Project, a.Company, a.Unit, a.Cost, a.Controller, a.Status, a.Commission)
	case "part":
		p := r.Parts[id]
		if p == nil {
			return result("missing")
		}
		value := fmt.Sprintf("%s:%d:%d:%d:%s:%d:%d", p.Asset, p.Cost, p.Residual, p.Life, p.Status, p.Book, p.Elapsed)
		if c.Version != 1 {
			value += fmt.Sprintf(":%d:%d", p.Accumulated, p.Impaired)
		}
		return row(id, "%s", value)
	case "detail":
		p := r.Parts[id]
		if p == nil {
			return result("missing")
		}
		if c.Day < 1 || c.Day > 1200 {
			return result("invalid")
		}
		e, ok := p.Charges[c.Day]
		if !ok {
			return result("missing")
		}
		return row(id, "%d:%d:%d", e.Opening, e.Charge, e.Closing)
	case "statement":
		s, ok := r.Statements[id]
		if !ok {
			return result("missing")
		}
		return row(id, "%d:%d:%d:%d:%d:%d", s.Month, s.Gross, s.Expense, s.Loss, s.Carrying, s.Gain)
	case "assessment":
		a := r.Assessments[id]
		if a == nil {
			return result("missing")
		}
		return row(id, "%s:%d:%d:%d:%s:%d", a.Component, a.Month, a.Value, a.Remaining, a.Status, a.Loss)
	case "sale":
		s, reason := r.Sale(id)
		if reason != "" {
			return result(reason)
		}
		return row(id, "%d:%s:%d:%d", s.Month, s.Actor, s.Proceeds, s.Gain)
	case "schedule":
		schedule, reason := r.Schedule(id)
		if reason != "" {
			return result(reason)
		}
		rows := make(map[string]string, len(schedule))
		for month, cost := range schedule {
			rows[strconv.Itoa(month)] = strconv.Itoa(cost)
		}
		return wire.Result{Code: "ok", Rows: rows}
	default:
		return result("unknown")
	}
}
