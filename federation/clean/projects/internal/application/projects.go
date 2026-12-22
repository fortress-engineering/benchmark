// Package application coordinates commands against a single authority's
// working copy. Empty rejection codes signal success to the adapters.
package application

import "network/group/projects/internal/delivery"

type Unit struct{ Company, Status string }

type Charter interface {
	Unit(site string) (Unit, string)
	SignProject(id, actor, mandate, unit string, cost int) string
}

type Portfolio struct {
	Today      int
	Projects   map[string]*delivery.Project
	Activities map[string]*delivery.Activity
	Costs      map[string]delivery.Posting
	Variations map[string]*delivery.Variation
}

func NewPortfolio() Portfolio {
	return Portfolio{Today: 1, Projects: map[string]*delivery.Project{}, Activities: map[string]*delivery.Activity{}, Costs: map[string]delivery.Posting{}, Variations: map[string]*delivery.Variation{}}
}

func (s *Portfolio) Advance(day int) string {
	if day <= s.Today {
		return "stale"
	}
	if day > 365000 {
		return "invalid"
	}
	s.Today = day
	return ""
}

func (s *Portfolio) Charter(id, site, manager string, budget, promise int, gateway Charter) string {
	if s.Projects[id] != nil {
		return "duplicate"
	}
	if budget < 1 || budget > 1000000 || promise < s.Today || promise > 365000 {
		return "invalid"
	}
	unit, reason := gateway.Unit(site)
	if reason != "" {
		return reason
	}
	if unit.Status != "active" {
		return "conflict"
	}
	s.Projects[id] = &delivery.Project{Unit: site, Company: unit.Company, Manager: manager, Budget: budget, Promise: promise, Status: "defining"}
	return ""
}

func (s *Portfolio) AddTask(id, project, kind string, duration, cost int) string {
	if s.Activities[id] != nil {
		return "duplicate"
	}
	p := s.Projects[project]
	if p == nil {
		return "missing"
	}
	if p.Status != "defining" {
		return "conflict"
	}
	switch kind {
	case "labor", "materials", "external":
	default:
		return "invalid"
	}
	if duration < 1 || duration > 3650 || cost < 1 || cost > 1000000 {
		return "invalid"
	}
	s.Activities[id] = &delivery.Activity{Project: project, Kind: kind, Duration: duration, Original: cost, Budget: cost, Status: "unstarted", Requires: map[string]bool{}}
	p.Tasks = append(p.Tasks, id)
	return ""
}

func (s *Portfolio) Dependency(id, ref string, detach bool) string {
	a, b := s.Activities[id], s.Activities[ref]
	if a == nil {
		return "missing"
	}
	if !detach && a.Status != "unstarted" {
		return "conflict"
	}
	if b == nil {
		return "missing"
	}
	if !detach && b.Status != "unstarted" {
		return "conflict"
	}
	if a.Project != b.Project {
		return "mismatch"
	}
	if s.Projects[a.Project].Status != "defining" {
		return "conflict"
	}
	if detach {
		return a.Detach(ref)
	}
	return a.Require(id, ref, s.Activities)
}

func (s *Portfolio) Plan(id string, start int) (delivery.Schedule, string) {
	p := s.Projects[id]
	if p == nil {
		return nil, "missing"
	}
	if p.Status != "defining" {
		return nil, "conflict"
	}
	if start < s.Today || start > 365000 {
		return nil, "invalid"
	}
	return p.Plan(start, s.Activities), ""
}

func (s *Portfolio) Freeze(id string, start int) string {
	plan, reason := s.Plan(id, start)
	if reason != "" {
		return reason
	}
	return s.Projects[id].Freeze(start, plan, s.Activities)
}

func (s *Portfolio) Frozen(id string) (*delivery.Project, string) {
	p := s.Projects[id]
	if p == nil {
		return nil, "missing"
	}
	if p.Baseline == nil {
		return nil, "conflict"
	}
	return p, ""
}

func (s *Portfolio) Certified(id string) (*delivery.Project, string) {
	p := s.Projects[id]
	if p == nil {
		return nil, "missing"
	}
	if p.Closed == 0 {
		return nil, "conflict"
	}
	return p, ""
}

func (s *Portfolio) Release(id, actor, mandate string, gateway Charter) string {
	p := s.Projects[id]
	if p == nil {
		return "missing"
	}
	if p.Status != "scheduled" {
		return "conflict"
	}
	if p.Manager == actor {
		return "separation"
	}
	if reason := gateway.SignProject(id, actor, mandate, p.Unit, p.Authorized); reason != "" {
		return reason
	}
	p.Status = "delivering"
	return ""
}

func (s *Portfolio) Start(id, actor string) string {
	a := s.Activities[id]
	if a == nil {
		return "missing"
	}
	p := s.Projects[a.Project]
	if a.Status != "unstarted" || p.Status != "delivering" {
		return "conflict"
	}
	return a.Begin(s.Today, p.Baseline[id].Earliest, actor, s.Activities)
}

func (s *Portfolio) Update(id, actor string, percent int) string {
	a := s.Activities[id]
	if a == nil {
		return "missing"
	}
	return a.Progress(actor, percent)
}

func (s *Portfolio) Check(id, actor, decision string) string {
	a := s.Activities[id]
	if a == nil {
		return "missing"
	}
	return a.Inspect(actor, s.Projects[a.Project].Manager, decision, s.Today)
}

func (s *Portfolio) Change(id, ref, actor string, amount int) string {
	if s.Variations[id] != nil {
		return "duplicate"
	}
	a := s.Activities[ref]
	if a == nil {
		return "missing"
	}
	p := s.Projects[a.Project]
	if !a.CanChange(p) {
		return "conflict"
	}
	if actor != p.Manager {
		return "denied"
	}
	if amount < 1 || amount > 1000000 {
		return "invalid"
	}
	s.Variations[id] = &delivery.Variation{Task: ref, Captured: a.Budget, Increase: amount, Status: "proposed"}
	return ""
}

func (s *Portfolio) Decide(id, actor, decision string) string {
	v := s.Variations[id]
	if v == nil {
		return "missing"
	}
	a := s.Activities[v.Task]
	return v.Decide(actor, decision, a, s.Projects[a.Project])
}

func (s *Portfolio) Close(id string) string {
	p := s.Projects[id]
	if p == nil {
		return "missing"
	}
	if p.Status != "delivering" {
		return "conflict"
	}
	for _, task := range p.Tasks {
		if s.Activities[task].Status != "accepted" {
			return "incomplete"
		}
	}
	for _, v := range s.Variations {
		if v.Status == "proposed" && s.Activities[v.Task].Project == id {
			return "pending"
		}
	}
	p.Final = p.Report(s.Today, s.Activities)
	p.Status, p.Closed = "closed", s.Today
	return ""
}

func (s *Portfolio) Archive(id string) string {
	p := s.Projects[id]
	if p == nil {
		return "missing"
	}
	if p.Status != "closed" {
		return "conflict"
	}
	p.Status = "archived"
	return ""
}
