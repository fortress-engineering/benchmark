// Package delivery owns project baselines, commitments and earned value.
package delivery

type Portfolio struct {
	Today    int
	Projects map[string]*Project
}

func NewPortfolio() Portfolio {
	return Portfolio{Today: 1, Projects: make(map[string]*Project)}
}

type Project struct {
	Unit, Company, Manager, Status string
	Budget, Promise, Authorized    int
	Tasks                          map[string]*Activity
	Changes                        map[string]*Variation
	Postings                       map[string]Cost
	Baseline                       Schedule
	Start, Closed                  int
	Final                          Performance
}

type Activity struct {
	Kind, Status, Lead                                 string
	Duration, Budget, Start, Percent, Accepted, Actual int
	Predecessors                                       map[string]bool
}

type Unit struct {
	Company string
	Active  bool
}

func (b *Portfolio) Advance(day int) string {
	if day <= b.Today {
		return "stale"
	}
	if day > 365000 {
		return "invalid"
	}
	b.Today = day
	return "ok"
}

func (b *Portfolio) Charter(id, site, manager string, budget, promise int, lookup func(string) (Unit, string)) string {
	if b.Projects[id] != nil {
		return "duplicate"
	}
	if budget < 1 || budget > 1000000 || promise < b.Today || promise > 365000 {
		return "invalid"
	}
	unit, code := lookup(site)
	if code != "ok" {
		return code
	}
	if !unit.Active {
		return "conflict"
	}
	b.Projects[id] = &Project{
		Unit: site, Company: unit.Company, Manager: manager, Status: "defining", Budget: budget, Promise: promise,
		Tasks: make(map[string]*Activity), Changes: make(map[string]*Variation), Postings: make(map[string]Cost),
	}
	return "ok"
}

// Activity IDs have portfolio scope even though the project owns the work.
func (b *Portfolio) Activity(id string) (string, *Project, *Activity) {
	for key, p := range b.Projects {
		if a := p.Tasks[id]; a != nil {
			return key, p, a
		}
	}
	return "", nil, nil
}

func (b *Portfolio) AddTask(id, ref, kind string, duration, cost int) string {
	if _, _, a := b.Activity(id); a != nil {
		return "duplicate"
	}
	p := b.Projects[ref]
	if p == nil {
		return "missing"
	}
	if p.Status != "defining" {
		return "conflict"
	}
	if (kind != "labor" && kind != "materials" && kind != "external") || duration < 1 || duration > 3650 || cost < 1 || cost > 1000000 {
		return "invalid"
	}
	p.Tasks[id] = &Activity{Kind: kind, Duration: duration, Budget: cost, Status: "unstarted", Predecessors: make(map[string]bool)}
	return "ok"
}

func (b *Portfolio) Dependency(id, ref string, detach bool) string {
	_, p, a := b.Activity(id)
	if a == nil {
		return "missing"
	}
	if !detach && a.Status != "unstarted" {
		return "conflict"
	}
	_, other, prerequisite := b.Activity(ref)
	if prerequisite == nil {
		return "missing"
	}
	if !detach && prerequisite.Status != "unstarted" {
		return "conflict"
	}
	if p != other {
		return "mismatch"
	}
	return p.link(id, ref, detach)
}
