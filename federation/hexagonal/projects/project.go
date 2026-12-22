package projects

import (
	"fmt"

	"network/group/projects/internal/delivery"
	"network/wire"
)

// Project handles planning, delivery and certification for one portfolio.
func Project(previous []byte, c wire.Command, call wire.Call) ([]byte, wire.Result) {
	return transact("project", previous, delivery.New, func(p *delivery.Portfolio) wire.Result {
		return projectCommand(p, c, peers{call})
	})
}

func projectCommand(p *delivery.Portfolio, c wire.Command, network peers) wire.Result {
	switch c.Op {
	case "advance":
		return result(p.Advance(c.Day))
	case "charter":
		return result(p.Charter(c.ID, c.Site, c.Actor, c.Amount, c.Day, network))
	case "task":
		return result(p.AddTask(c.ID, c.Ref, c.Kind, c.Units, c.Amount))
	case "precede":
		return result(p.Precede(c.ID, c.Ref))
	case "detach":
		return result(p.Detach(c.ID, c.Ref))
	case "plan":
		return scheduleRows(p.Plan(c.ID, c.Day))
	case "freeze":
		return result(p.Freeze(c.ID, c.Day))
	case "baseline":
		return scheduleRows(p.Baseline(c.ID))
	case "release":
		return result(p.Release(c.ID, c.Actor, c.Ref, network))
	case "start":
		return result(p.Start(c.ID, c.Actor))
	case "update":
		return result(p.Update(c.ID, c.Actor, c.Units))
	case "check":
		return result(p.Check(c.ID, c.Actor, c.Kind))
	case "post":
		return result(p.Post(c.ID, c.Ref, c.Key, network))
	case "change":
		return result(p.Change(c.ID, c.Ref, c.Actor, c.Amount))
	case "decide":
		return result(p.Decide(c.ID, c.Actor, c.Kind))
	case "close":
		return result(p.Close(c.ID))
	case "archive":
		return result(p.Archive(c.ID))
	case "project":
		j := p.Projects[c.ID]
		if j == nil {
			return result("missing")
		}
		return row(c.ID, "%s:%s:%s:%d:%d:%s:%d", j.Unit, j.Company, j.Manager, j.Budget, j.Promise, j.Status, j.Authorized)
	case "cost":
		post := p.Costs[c.ID]
		if post == nil {
			return result("missing")
		}
		return row(c.ID, "%s:%s:%d", post.Task, post.Key, post.Charge)
	case "activity":
		t := p.Tasks[c.ID]
		if t == nil {
			return result("missing")
		}
		lead := t.Lead
		if lead == "" {
			lead = "-"
		}
		return row(c.ID, "%s:%s:%d:%d:%s:%s:%d:%d:%d:%d", t.Project, t.Kind, t.Duration, t.Budget, t.Status, lead, t.Start, t.Percent, t.Accepted, t.Actual)
	case "variation":
		v := p.Changes[c.ID]
		if v == nil {
			return result("missing")
		}
		return row(c.ID, "%s:%d:%d:%s", v.Task, v.Captured, v.Increase, v.Status)
	case "report":
		r, code := p.Report(c.ID)
		if code != "ok" {
			return result(code)
		}
		return row(c.ID, "%d:%d:%d:%d:%d", r.Planned, r.Earned, r.Actual, r.Earned-r.Planned, r.Earned-r.Actual)
	case "certificate":
		j, code := p.Certificate(c.ID)
		if code != "ok" {
			return result(code)
		}
		value := fmt.Sprintf("%s:%s:%d:%d:%d:%d", j.Company, j.Unit, j.Start, j.Closed, j.Budget, j.Final.Actual)
		if c.Version != 1 {
			value += ":" + j.Manager
		}
		return rows(map[string]string{c.ID: value})
	default:
		return result("unknown")
	}
}

func scheduleRows(dates map[string]delivery.Dates, code string) wire.Result {
	if code != "ok" {
		return result(code)
	}
	result := make(map[string]string, len(dates))
	for id, d := range dates {
		result[id] = fmt.Sprintf("%d:%d:%d:%d", d.Earliest, d.Finish, d.Latest, d.Latest-d.Earliest)
	}
	return rows(result)
}
