// Package delivery owns the project lifecycle. Its methods operate on a
// single portfolio, with each outside dependency supplied at the point of use.
package delivery

type Portfolio struct {
	Today    int
	Projects map[string]*Project
	Tasks    map[string]*Task
	Costs    map[string]*Cost
	Changes  map[string]*Variation
}

func New() *Portfolio {
	return &Portfolio{Today: 1, Projects: make(map[string]*Project), Tasks: make(map[string]*Task),
		Costs: make(map[string]*Cost), Changes: make(map[string]*Variation)}
}

type Project struct {
	Unit, Company, Manager    string
	Budget, Promise           int
	Status                    string
	Authorized, Start, Closed int
	Baseline                  map[string]Dates
	Final                     Performance
}

type Task struct {
	Project, Kind                    string
	Duration, Original, Budget       int
	Status, Lead                     string
	Start, Percent, Accepted, Actual int
	Requires                         map[string]bool
}

type Directory interface {
	Unit(id string) (company string, active bool, code string)
}

func (p *Portfolio) Advance(day int) string {
	if day <= p.Today {
		return "stale"
	}
	if day > 365000 {
		return "invalid"
	}
	p.Today = day
	return "ok"
}

func positive(amount int) bool { return amount >= 1 && amount <= 1000000 }

func (p *Portfolio) Charter(id, unit, manager string, amount, promise int, directory Directory) string {
	if p.Projects[id] != nil {
		return "duplicate"
	}
	if !positive(amount) || promise < p.Today || promise > 365000 {
		return "invalid"
	}
	company, active, code := directory.Unit(unit)
	if code != "ok" {
		return code
	}
	if !active {
		return "conflict"
	}
	p.Projects[id] = &Project{Unit: unit, Company: company, Manager: manager, Budget: amount, Promise: promise, Status: "defining"}
	return "ok"
}

func (p *Portfolio) AddTask(id, project, kind string, duration, cost int) string {
	if p.Tasks[id] != nil {
		return "duplicate"
	}
	job := p.Projects[project]
	if job == nil {
		return "missing"
	}
	if job.Status != "defining" {
		return "conflict"
	}
	if kind != "labor" && kind != "materials" && kind != "external" {
		return "invalid"
	}
	if duration < 1 || duration > 3650 || !positive(cost) {
		return "invalid"
	}
	p.Tasks[id] = &Task{Project: project, Kind: kind, Duration: duration, Original: cost, Budget: cost,
		Status: "unstarted", Requires: make(map[string]bool)}
	return "ok"
}

func (p *Portfolio) Precede(id, prerequisite string) string {
	t := p.Tasks[id]
	if t == nil {
		return "missing"
	}
	if t.Status != "unstarted" {
		return "conflict"
	}
	before := p.Tasks[prerequisite]
	if before == nil {
		return "missing"
	}
	if before.Status != "unstarted" {
		return "conflict"
	}
	if before.Project != t.Project {
		return "mismatch"
	}
	if p.Projects[t.Project].Status != "defining" {
		return "conflict"
	}
	if t.Requires[prerequisite] {
		return "duplicate"
	}
	// Walk backward from the proposed predecessor without changing the graph.
	seen := make(map[string]bool)
	p.visit(prerequisite, seen, nil)
	if seen[id] {
		return "cycle"
	}
	t.Requires[prerequisite] = true
	return "ok"
}

func (p *Portfolio) Detach(id, prerequisite string) string {
	t, before := p.Tasks[id], p.Tasks[prerequisite]
	if t == nil || before == nil {
		return "missing"
	}
	if t.Project != before.Project {
		return "mismatch"
	}
	if p.Projects[t.Project].Status != "defining" {
		return "conflict"
	}
	if !t.Requires[prerequisite] {
		return "missing"
	}
	delete(t.Requires, prerequisite)
	return "ok"
}

// visit emits each task once, after all prerequisites.
func (p *Portfolio) visit(id string, seen map[string]bool, emit func(string)) {
	if seen[id] {
		return
	}
	seen[id] = true
	for dep := range p.Tasks[id].Requires {
		p.visit(dep, seen, emit)
	}
	if emit != nil {
		emit(id)
	}
}

type Dates struct{ Earliest, Finish, Latest int }

func (p *Portfolio) Plan(project string, day int) (map[string]Dates, string) {
	job := p.Projects[project]
	if job == nil {
		return nil, "missing"
	}
	if job.Status != "defining" {
		return nil, "conflict"
	}
	if day < p.Today || day > 365000 {
		return nil, "invalid"
	}
	dates := make(map[string]Dates)
	seen := make(map[string]bool)
	var order []string
	for id, t := range p.Tasks {
		if t.Project == project {
			p.visit(id, seen, func(k string) { order = append(order, k) })
		}
	}
	for _, id := range order {
		t := p.Tasks[id]
		start := day
		for dep := range t.Requires {
			start = max(start, dates[dep].Finish+1)
		}
		dates[id] = Dates{start, start + t.Duration - 1, job.Promise - t.Duration + 1}
	}
	// In reverse order the successor's latest start is already final.
	for i := len(order) - 1; i >= 0; i-- {
		id := order[i]
		for dep := range p.Tasks[id].Requires {
			d := dates[dep]
			d.Latest = min(d.Latest, dates[id].Latest-p.Tasks[dep].Duration)
			dates[dep] = d
		}
	}
	return dates, "ok"
}

func (p *Portfolio) Freeze(project string, day int) string {
	dates, code := p.Plan(project, day)
	if code != "ok" {
		return code
	}
	if len(dates) == 0 {
		return "empty"
	}
	job := p.Projects[project]
	cost := 0
	late := false
	for id, d := range dates {
		cost += p.Tasks[id].Original
		late = late || d.Latest < d.Earliest
	}
	if cost > job.Budget {
		return "budget"
	}
	if late {
		return "late"
	}
	job.Baseline, job.Authorized, job.Start, job.Status = dates, cost, day, "scheduled"
	return "ok"
}

func (p *Portfolio) Baseline(id string) (map[string]Dates, string) {
	job := p.Projects[id]
	if job == nil {
		return nil, "missing"
	}
	if job.Baseline == nil {
		return nil, "conflict"
	}
	return job.Baseline, "ok"
}
