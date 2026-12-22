package projects

import (
	"network/group/projects/internal/capital"
	"network/wire"
	"strconv"
)

func Assets(previous []byte, c wire.Command, call wire.Call) ([]byte, wire.Result) {
	return transact("assets", previous, capital.NewRegister, func(r *capital.Register) wire.Result {
		peer := &peers{call: call}
		reply := assetCommand(r, c, peer)
		if peer.failure != nil {
			return *peer.failure
		}
		return reply
	})
}

func (p *peers) certificate(id string) (capital.Certificate, string) {
	fields, code := p.read("project", "certificate", id, 7)
	if code != "ok" {
		return capital.Certificate{}, code
	}
	return capital.Certificate{Company: fields[0], Unit: fields[1], Manager: fields[6], Actual: number(fields[5])}, "ok"
}

func assetCommand(r *capital.Register, c wire.Command, peer *peers) wire.Result {
	id := c.ID
	switch c.Op {
	case "acquire":
		return result(r.Acquire(id, c.Ref, c.Actor, peer.certificate))
	case "component":
		return result(r.Stage(id, c.Ref, c.Amount, c.Tax, c.Units))
	case "activate":
		return result(r.Assets[id].Activate(c.Actor, r.Month, peer.procure("assets", id, c.Actor, c.Key)))
	case "assess":
		return result(r.Assess(id, c.Ref, c.Actor, c.Amount, c.Units))
	case "decide":
		return result(r.Decide(id, c.Actor, c.Kind))
	case "close":
		return result(r.Close(id))
	case "current":
		return row("month", r.Month)
	case "register":
		a := r.Assets[id]
		if a == nil {
			return result("missing")
		}
		return row(id, a.Project, a.Company, a.Unit, a.Cost, a.Controller, a.Status, a.Commission)
	case "assessment":
		_, v := r.Assessment(id)
		if v == nil {
			return result("missing")
		}
		return row(id, v.Component, v.Month, v.NewValue, v.Remaining, v.Status, v.Loss)
	case "statement":
		s, ok := r.Seals[id]
		if !ok {
			return result("missing")
		}
		return row(id, s.Month, s.Gross, s.Expense, s.Loss, s.Carrying, s.Gain)
	default:
		return componentCommand(r, c)
	}
}

func componentCommand(r *capital.Register, c wire.Command) wire.Result {
	id := c.ID
	ref, a, part := r.Part(id)
	switch c.Op {
	case "remove":
		return result(part.Remove())
	case "charge":
		return result(part.Charge(r.Month))
	case "undo":
		return result(a.Undo(id, c.Actor, r.Month))
	case "dispose":
		return result(a.Dispose(id, c.Actor, c.Amount, r.Month))
	case "part":
		if part == nil {
			return result("missing")
		}
		fields := []any{ref, part.Cost, part.Residual, part.Life, part.Status, part.Book, part.Elapsed}
		if c.Version != 1 {
			fields = append(fields, part.Accumulated, part.Impaired)
		}
		return row(id, fields...)
	case "detail":
		if part == nil {
			return result("missing")
		}
		if c.Day < 1 || c.Day > 1200 {
			return result("invalid")
		}
		entry, ok := part.Charges[c.Day]
		if !ok {
			return result("missing")
		}
		return row(id, entry.Opening, entry.Charge, entry.Closing)
	case "sale":
		if part == nil {
			return result("missing")
		}
		s := part.Sale
		if s == nil {
			return result("conflict")
		}
		return row(id, s.Month, s.Actor, s.Proceeds, s.Gain)
	case "schedule":
		amounts, code := part.Schedule(r.Month)
		if code != "ok" {
			return result(code)
		}
		m := make(map[string]string, len(amounts))
		for month, charge := range amounts {
			m[strconv.Itoa(month)] = strconv.Itoa(charge)
		}
		return rows(m)
	default:
		return result("unknown")
	}
}
