package projects

import (
	"fmt"
	"network/group/projects/internal/delivery"
	"network/wire"
)

func Project(previous []byte, c wire.Command, call wire.Call) ([]byte, wire.Result) {
	return transact("project", previous, delivery.NewPortfolio, func(b *delivery.Portfolio) wire.Result {
		peer := &peers{call: call}
		reply := projectCommand(b, c, peer)
		if peer.failure != nil {
			return *peer.failure
		}
		return reply
	})
}

func (p *peers) unit(id string) (delivery.Unit, string) {
	fields, code := p.read("charter", "unit", id, 4)
	if code != "ok" {
		return delivery.Unit{}, code
	}
	return delivery.Unit{Company: fields[0], Active: fields[3] == "active"}, "ok"
}

func (p *peers) fact(kind, id string) (delivery.Fact, string) {
	var f delivery.Fact
	switch kind {
	case "labor":
		fields, code := p.read("roster", "record", id, 10)
		if code != "ok" {
			return f, code
		}
		f.Company, f.Wage, f.Hours = fields[3], number(fields[7]), number(fields[8])
	case "materials":
		fields, code := p.read("plant", "entry", id, 7)
		if code != "ok" {
			return f, code
		}
		f.Materials, f.Labor = number(fields[5]), number(fields[6])
	case "external":
		fields, code := p.read("treasury", "wire", id, 8)
		if code != "ok" {
			return f, code
		}
		f.Principal, f.Toll, f.Final = number(fields[1]), number(fields[2]), fields[7] == "final"
	default:
		return f, "invalid"
	}
	return f, "ok"
}

func projectCommand(b *delivery.Portfolio, c wire.Command, peer *peers) wire.Result {
	p := b.Projects[c.ID]
	switch c.Op {
	case "advance":
		return result(b.Advance(c.Day))
	case "charter":
		return result(b.Charter(c.ID, c.Site, c.Actor, c.Amount, c.Day, peer.unit))
	case "task":
		return result(b.AddTask(c.ID, c.Ref, c.Kind, c.Units, c.Amount))
	case "precede", "detach":
		return result(b.Dependency(c.ID, c.Ref, c.Op == "detach"))
	case "freeze":
		return result(p.Freeze(c.Day, b.Today))
	case "release":
		return result(p.Release(c.Actor, peer.procure("project", c.ID, c.Actor, c.Ref)))
	case "start":
		_, owner, _ := b.Activity(c.ID)
		return result(owner.StartTask(c.ID, c.Actor, b.Today))
	case "update":
		_, _, a := b.Activity(c.ID)
		return result(a.Update(c.Actor, c.Units))
	case "check":
		_, owner, _ := b.Activity(c.ID)
		return result(owner.Check(c.ID, c.Actor, c.Kind, b.Today))
	case "post":
		return result(b.Post(c.ID, c.Ref, c.Key, peer.fact))
	case "change":
		return result(b.Propose(c.ID, c.Ref, c.Actor, c.Amount))
	case "decide":
		owner, _ := b.Variation(c.ID)
		return result(owner.Decide(c.ID, c.Actor, c.Kind))
	case "close":
		return result(p.Close(b.Today))
	case "archive":
		return result(p.Archive())
	default:
		return projectRead(b, c)
	}
}

func scheduleRows(dates delivery.Schedule) wire.Result {
	m := make(map[string]string, len(dates))
	for id, w := range dates {
		m[id] = fmt.Sprintf("%d:%d:%d:%d", w.Earliest, w.Finish, w.Latest, w.Float())
	}
	return rows(m)
}

func projectRead(b *delivery.Portfolio, c wire.Command) wire.Result {
	id := c.ID
	p := b.Projects[id]
	switch c.Op {
	case "plan":
		dates, code := p.Plan(c.Day, b.Today)
		if code != "ok" {
			return result(code)
		}
		return scheduleRows(dates)
	case "project":
		if p == nil {
			return result("missing")
		}
		return row(id, p.Unit, p.Company, p.Manager, p.Budget, p.Promise, p.Status, p.Authorized)
	case "baseline", "report":
		if p == nil {
			return result("missing")
		}
		if p.Baseline == nil {
			return result("conflict")
		}
		if c.Op == "baseline" {
			return scheduleRows(p.Baseline)
		}
		v := p.Report(b.Today)
		return row(id, v.Planned, v.Earned, v.Actual, v.Earned-v.Planned, v.Earned-v.Actual)
	case "certificate":
		if p == nil {
			return result("missing")
		}
		if p.Closed == 0 {
			return result("conflict")
		}
		fields := []any{p.Company, p.Unit, p.Start, p.Closed, p.Budget, p.Final.Actual}
		if c.Version != 1 {
			fields = append(fields, p.Manager)
		}
		return row(id, fields...)
	case "activity":
		ref, _, a := b.Activity(id)
		if a == nil {
			return result("missing")
		}
		return row(id, ref, a.Kind, a.Duration, a.Budget, a.Status, a.Lead, a.Start, a.Percent, a.Accepted, a.Actual)
	case "cost":
		entry, ok := b.Cost(id)
		if !ok {
			return result("missing")
		}
		return row(id, entry.Task, entry.Key, entry.Charge)
	case "variation":
		_, v := b.Variation(id)
		if v == nil {
			return result("missing")
		}
		return row(id, v.Task, v.Captured, v.Increase, v.Status)
	default:
		return result("unknown")
	}
}
