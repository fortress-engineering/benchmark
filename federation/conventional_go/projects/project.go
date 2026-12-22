package projects

import (
	"encoding/json"
	"fmt"

	"network/wire"
)

type portfolio struct {
	Today    int
	Projects map[string]*project
	Tasks    map[string]*activity
	Costs    map[string]posting
	Changes  map[string]*variation
}

type project struct {
	Unit, Company, Manager, Status string
	Budget, Promise, Authorized    int
	Start, Closed                  int
	Baseline                       map[string]dates
}

type activity struct {
	Project, Kind, Status, Lead      string
	Duration, Original, Budget       int
	Start, Percent, Accepted, Actual int
	Requires                         map[string]bool
}

type posting struct {
	Task, Key string
	Charge    int
}

type variation struct {
	Task, Status       string
	Captured, Increase int
}

// Project handles one project command against a complete portfolio snapshot.
func Project(previous []byte, c wire.Command, call wire.Call) ([]byte, wire.Result) {
	var s portfolio
	if previous == nil {
		s = portfolio{
			Today: 1, Projects: make(map[string]*project), Tasks: make(map[string]*activity),
			Costs: make(map[string]posting), Changes: make(map[string]*variation),
		}
	} else if json.Unmarshal(previous, &s) != nil || s.Today < 1 || s.Today > 365000 ||
		s.Projects == nil || s.Tasks == nil || s.Costs == nil || s.Changes == nil {
		panic("invalid project snapshot")
	}
	return finish(previous, &s, s.handle(c, call))
}

func (s *portfolio) handle(c wire.Command, call wire.Call) wire.Result {
	switch c.Op {
	case "advance":
		if c.Day <= s.Today {
			return code("stale")
		}
		if c.Day > 365000 {
			return code("invalid")
		}
		s.Today = c.Day
		return code("ok")
	case "charter":
		return s.charter(c, call)
	case "task":
		return s.addTask(c)
	case "precede", "detach":
		return s.dependency(c)
	case "plan", "freeze", "baseline":
		return s.schedule(c)
	case "release", "close", "archive", "project", "report", "certificate":
		return s.lifecycle(c, call)
	case "start", "update", "check", "activity":
		return s.progress(c)
	case "post":
		return s.post(c, call)
	case "cost":
		p, ok := s.Costs[c.ID]
		if !ok {
			return code("missing")
		}
		return row(c.ID, fmt.Sprintf("%s:%s:%d", p.Task, p.Key, p.Charge))
	case "change":
		return s.propose(c)
	case "decide", "variation":
		return s.review(c)
	default:
		return code("unknown")
	}
}

func (s *portfolio) charter(c wire.Command, call wire.Call) wire.Result {
	if s.Projects[c.ID] != nil {
		return code("duplicate")
	}
	if c.Amount < 1 || c.Amount > 1000000 || c.Day < s.Today || c.Day > 365000 {
		return code("invalid")
	}
	unit, result := fact(call, "charter", "unit", c.Site, 4)
	if result.Code != "ok" {
		return result
	}
	if unit[3] != "active" {
		return code("conflict")
	}
	s.Projects[c.ID] = &project{
		Unit: c.Site, Company: unit[0], Manager: c.Actor, Budget: c.Amount,
		Promise: c.Day, Status: "defining",
	}
	return code("ok")
}

func (s *portfolio) lifecycle(c wire.Command, call wire.Call) wire.Result {
	p := s.Projects[c.ID]
	if p == nil {
		return code("missing")
	}
	switch c.Op {
	case "release":
		if p.Status != "scheduled" {
			return code("conflict")
		}
		if c.Actor == p.Manager {
			return code("separation")
		}
		result := peer(call, "charter", wire.Command{
			Op: "sign", ID: c.ID, Actor: c.Actor, Ref: c.Ref, Site: p.Unit,
			Key: "project", Kind: "procure", Amount: p.Authorized,
		})
		if result.Code != "ok" {
			return result
		}
		p.Status = "delivering"
	case "close":
		if p.Status != "delivering" {
			return code("conflict")
		}
		for _, t := range s.Tasks {
			if t.Project == c.ID && t.Status != "accepted" {
				return code("incomplete")
			}
		}
		for _, v := range s.Changes {
			if v.Status == "proposed" && s.Tasks[v.Task].Project == c.ID {
				return code("pending")
			}
		}
		// Accepted tasks can no longer change. Pin the last day of planned value.
		p.Closed, p.Status = s.Today, "closed"
	case "archive":
		if p.Status != "closed" {
			return code("conflict")
		}
		p.Status = "archived"
	case "project":
		return row(c.ID, fmt.Sprintf("%s:%s:%s:%d:%d:%s:%d", p.Unit, p.Company, p.Manager,
			p.Budget, p.Promise, p.Status, p.Authorized))
	case "report":
		if p.Baseline == nil {
			return code("conflict")
		}
		planned, earned, actual := s.performance(p)
		return row(c.ID, fmt.Sprintf("%d:%d:%d:%d:%d", planned, earned, actual, earned-planned, earned-actual))
	case "certificate":
		if p.Closed == 0 {
			return code("conflict")
		}
		_, _, actual := s.performance(p)
		certificate := fmt.Sprintf("%s:%s:%d:%d:%d:%d", p.Company, p.Unit, p.Start, p.Closed, p.Budget, actual)
		if c.Version != 1 {
			certificate += ":" + p.Manager
		}
		return row(c.ID, certificate)
	}
	return code("ok")
}

func (s *portfolio) performance(p *project) (planned, earned, actual int) {
	day := s.Today
	if p.Closed != 0 {
		day = p.Closed
	}
	for id, d := range p.Baseline {
		t := s.Tasks[id]
		if d.Finish <= day {
			planned += t.Original
		}
		earned += t.Budget * t.Percent / 100
		actual += t.Actual
	}
	return
}
