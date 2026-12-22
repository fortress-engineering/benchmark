package projects

import (
	"fmt"
	"strconv"

	"network/group/projects/internal/capital"
	"network/wire"
)

// Assets handles commissioning, valuation and monthly postings.
func Assets(previous []byte, c wire.Command, call wire.Call) ([]byte, wire.Result) {
	return transact("assets", previous, capital.New, func(r *capital.Register) wire.Result {
		return assetCommand(r, c, peers{call})
	})
}

func assetCommand(r *capital.Register, c wire.Command, network peers) wire.Result {
	switch c.Op {
	case "acquire":
		return result(r.Acquire(c.ID, c.Ref, c.Actor, network))
	case "component":
		return result(r.Component(c.ID, c.Ref, c.Amount, c.Tax, c.Units))
	case "remove":
		return result(r.Remove(c.ID))
	case "activate":
		return result(r.Activate(c.ID, c.Actor, c.Key, network))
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
	case "register":
		a := r.Assets[c.ID]
		if a == nil {
			return result("missing")
		}
		return row(c.ID, "%s:%s:%s:%d:%s:%s:%d", a.Project, a.Company, a.Unit, a.Cost, a.Controller, a.Status, a.Commission)
	case "part":
		p := r.Parts[c.ID]
		if p == nil {
			return result("missing")
		}
		value := fmt.Sprintf("%s:%d:%d:%d:%s:%d:%d", p.Asset, p.Cost, p.Residual, p.Life, p.Status, p.Book, p.Elapsed)
		if c.Version != 1 {
			value += fmt.Sprintf(":%d:%d", p.Accumulated, p.Impaired)
		}
		return rows(map[string]string{c.ID: value})
	case "detail":
		e, code := r.Detail(c.ID, c.Day)
		if code != "ok" {
			return result(code)
		}
		return row(c.ID, "%d:%d:%d", e.Opening, e.Charge, e.Closing)
	case "statement":
		s := r.Seals[c.ID]
		if s == nil {
			return result("missing")
		}
		return row(c.ID, "%d:%d:%d:%d:%d:%d", s.Month, s.Gross, s.Expense, s.Loss, s.Carrying, s.Gain)
	case "current":
		return row("month", "%d", r.Month)
	case "assessment":
		a := r.Assessments[c.ID]
		if a == nil {
			return result("missing")
		}
		return row(c.ID, "%s:%d:%d:%d:%s:%d", a.Component, a.Month, a.NewValue, a.Remaining, a.Status, a.Loss)
	case "sale":
		s, code := r.Sale(c.ID)
		if code != "ok" {
			return result(code)
		}
		return row(c.ID, "%d:%s:%d:%d", s.Month, s.Actor, s.Proceeds, s.Gain)
	case "schedule":
		charges, code := r.Schedule(c.ID)
		if code != "ok" {
			return result(code)
		}
		values := make(map[string]string, len(charges))
		for month, charge := range charges {
			values[strconv.Itoa(month)] = strconv.Itoa(charge)
		}
		return rows(values)
	default:
		return result("unknown")
	}
}
