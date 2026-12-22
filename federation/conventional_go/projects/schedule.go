package projects

import (
	"fmt"

	"network/wire"
)

type dates struct {
	Earliest, Finish, Latest int
}

func (s *portfolio) addTask(c wire.Command) wire.Result {
	if s.Tasks[c.ID] != nil {
		return code("duplicate")
	}
	p := s.Projects[c.Ref]
	if p == nil {
		return code("missing")
	}
	if p.Status != "defining" {
		return code("conflict")
	}
	if c.Kind != "labor" && c.Kind != "materials" && c.Kind != "external" {
		return code("invalid")
	}
	if c.Units < 1 || c.Units > 3650 || c.Amount < 1 || c.Amount > 1000000 {
		return code("invalid")
	}
	s.Tasks[c.ID] = &activity{
		Project: c.Ref, Kind: c.Kind, Duration: c.Units, Original: c.Amount,
		Budget: c.Amount, Status: "unstarted", Requires: make(map[string]bool),
	}
	return code("ok")
}

func (s *portfolio) dependency(c wire.Command) wire.Result {
	task := s.Tasks[c.ID]
	if task == nil {
		return code("missing")
	}
	if c.Op == "precede" && task.Status != "unstarted" {
		return code("conflict")
	}
	prior := s.Tasks[c.Ref]
	if prior == nil {
		return code("missing")
	}
	if c.Op == "precede" && prior.Status != "unstarted" {
		return code("conflict")
	}
	if task.Project != prior.Project {
		return code("mismatch")
	}
	if s.Projects[task.Project].Status != "defining" {
		return code("conflict")
	}
	if c.Op == "detach" {
		if !task.Requires[c.Ref] {
			return code("missing")
		}
		delete(task.Requires, c.Ref)
		return code("ok")
	}
	if task.Requires[c.Ref] {
		return code("duplicate")
	}
	if s.dependsOn(c.Ref, c.ID, make(map[string]bool)) {
		return code("cycle")
	}
	task.Requires[c.Ref] = true
	return code("ok")
}

func (s *portfolio) dependsOn(id, target string, seen map[string]bool) bool {
	if id == target {
		return true
	}
	if seen[id] {
		return false
	}
	seen[id] = true
	for ref := range s.Tasks[id].Requires {
		if s.dependsOn(ref, target, seen) {
			return true
		}
	}
	return false
}

func (s *portfolio) schedule(c wire.Command) wire.Result {
	p := s.Projects[c.ID]
	if p == nil {
		return code("missing")
	}
	if c.Op == "baseline" {
		if p.Baseline == nil {
			return code("conflict")
		}
		return dateRows(p.Baseline)
	}
	if p.Status != "defining" {
		return code("conflict")
	}
	if c.Day < s.Today || c.Day > 365000 {
		return code("invalid")
	}
	plan, total := s.plan(c.ID, c.Day, p.Promise)
	if c.Op == "plan" {
		return dateRows(plan)
	}
	if len(plan) == 0 {
		return code("empty")
	}
	if total > p.Budget {
		return code("budget")
	}
	for _, d := range plan {
		if d.Latest < d.Earliest {
			return code("late")
		}
	}
	p.Baseline, p.Authorized, p.Start, p.Status = plan, total, c.Day, "scheduled"
	return code("ok")
}

func dateRows(plan map[string]dates) wire.Result {
	values := make(map[string]string, len(plan))
	for id, d := range plan {
		values[id] = fmt.Sprintf("%d:%d:%d:%d", d.Earliest, d.Finish, d.Latest, d.Latest-d.Earliest)
	}
	return rows(values)
}

// A topological pass propagates inclusive finish dates forward. Reversing
// that order propagates each successor's latest start back to its parents.
func (s *portfolio) plan(projectID string, start, promise int) (map[string]dates, int) {
	plan := make(map[string]dates)
	children := make(map[string][]string)
	remaining := make(map[string]int)
	var order []string
	total := 0
	for id, t := range s.Tasks {
		if t.Project != projectID {
			continue
		}
		total += t.Budget
		plan[id] = dates{Earliest: start, Latest: promise - t.Duration + 1}
		remaining[id] = len(t.Requires)
		if remaining[id] == 0 {
			order = append(order, id)
		}
		for prior := range t.Requires {
			children[prior] = append(children[prior], id)
		}
	}
	for i := 0; i < len(order); i++ {
		id := order[i]
		d := plan[id]
		d.Finish = d.Earliest + s.Tasks[id].Duration - 1
		plan[id] = d
		for _, next := range children[id] {
			child := plan[next]
			child.Earliest = max(child.Earliest, d.Finish+1)
			plan[next] = child
			remaining[next]--
			if remaining[next] == 0 {
				order = append(order, next)
			}
		}
	}
	if len(order) != len(plan) {
		panic("invalid project dependencies")
	}
	for i := len(order) - 1; i >= 0; i-- {
		id := order[i]
		for prior := range s.Tasks[id].Requires {
			parent := plan[prior]
			parent.Latest = min(parent.Latest, plan[id].Latest-s.Tasks[prior].Duration)
			plan[prior] = parent
		}
	}
	return plan, total
}
