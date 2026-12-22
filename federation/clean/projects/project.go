package projects

import (
	"fmt"
	"network/group/projects/internal/application"
	"network/group/projects/internal/delivery"
	"network/wire"
)

func projectCommand(s *application.Portfolio, c wire.Command, p peers) wire.Result {
	switch c.Op {
	case "advance":
		return result(s.Advance(c.Day))
	case "charter":
		return result(s.Charter(c.ID, c.Site, c.Actor, c.Amount, c.Day, p))
	case "task":
		return result(s.AddTask(c.ID, c.Ref, c.Kind, c.Units, c.Amount))
	case "precede", "detach":
		return result(s.Dependency(c.ID, c.Ref, c.Op == "detach"))
	case "freeze":
		return result(s.Freeze(c.ID, c.Day))
	case "release":
		return result(s.Release(c.ID, c.Actor, c.Ref, p))
	case "start":
		return result(s.Start(c.ID, c.Actor))
	case "update":
		return result(s.Update(c.ID, c.Actor, c.Units))
	case "check":
		return result(s.Check(c.ID, c.Actor, c.Kind))
	case "post":
		return result(s.Post(c.ID, c.Ref, c.Key, p))
	case "change":
		return result(s.Change(c.ID, c.Ref, c.Actor, c.Amount))
	case "decide":
		return result(s.Decide(c.ID, c.Actor, c.Kind))
	case "close":
		return result(s.Close(c.ID))
	case "archive":
		return result(s.Archive(c.ID))
	default:
		return projectRead(s, c)
	}
}

func scheduleRows(plan delivery.Schedule) wire.Result {
	rows := make(map[string]string, len(plan))
	for id, w := range plan {
		rows[id] = fmt.Sprintf("%d:%d:%d:%d", w.Earliest, w.Finish, w.Latest, w.Float())
	}
	return wire.Result{Code: "ok", Rows: rows}
}

func projectRead(s *application.Portfolio, c wire.Command) wire.Result {
	id := c.ID
	switch c.Op {
	case "plan":
		plan, reason := s.Plan(id, c.Day)
		if reason != "" {
			return result(reason)
		}
		return scheduleRows(plan)
	case "baseline", "report":
		p, reason := s.Frozen(id)
		if reason != "" {
			return result(reason)
		}
		if c.Op == "baseline" {
			return scheduleRows(p.Baseline)
		}
		r := p.Report(s.Today, s.Activities)
		return row(id, "%d:%d:%d:%d:%d", r.Planned, r.Earned, r.Actual, r.ScheduleVariance(), r.CostVariance())
	case "project":
		p := s.Projects[id]
		if p == nil {
			return result("missing")
		}
		return row(id, "%s:%s:%s:%d:%d:%s:%d", p.Unit, p.Company, p.Manager, p.Budget, p.Promise, p.Status, p.Authorized)
	case "cost":
		charge, ok := s.Costs[id]
		if !ok {
			return result("missing")
		}
		return row(id, "%s:%s:%d", charge.Task, charge.Key, charge.Charge)
	case "activity":
		a := s.Activities[id]
		if a == nil {
			return result("missing")
		}
		lead := a.Lead
		if lead == "" {
			lead = "-"
		}
		return row(id, "%s:%s:%d:%d:%s:%s:%d:%d:%d:%d", a.Project, a.Kind, a.Duration, a.Budget, a.Status, lead, a.Start, a.Percent, a.Accepted, a.Actual)
	case "variation":
		v := s.Variations[id]
		if v == nil {
			return result("missing")
		}
		return row(id, "%s:%d:%d:%s", v.Task, v.Captured, v.Increase, v.Status)
	case "certificate":
		p, reason := s.Certified(id)
		if reason != "" {
			return result(reason)
		}
		value := fmt.Sprintf("%s:%s:%d:%d:%d:%d", p.Company, p.Unit, p.Start, p.Closed, p.Budget, p.Final.Actual)
		if c.Version != 1 {
			value += ":" + p.Manager
		}
		return row(id, "%s", value)
	default:
		return result("unknown")
	}
}
