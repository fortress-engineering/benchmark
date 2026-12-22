package delivery

type Window struct {
	Earliest, Finish, Latest int
	OriginalBudget           int
}

func (w Window) Float() int { return w.Latest - w.Earliest }

type Schedule map[string]Window

func (p *Project) link(id, ref string, detach bool) string {
	if p.Status != "defining" {
		return "conflict"
	}
	edges := p.Tasks[id].Predecessors
	if detach {
		if !edges[ref] {
			return "missing"
		}
		delete(edges, ref)
		return "ok"
	}
	if edges[ref] {
		return "duplicate"
	}
	if p.dependsOn(ref, id) {
		return "cycle"
	}
	edges[ref] = true
	return "ok"
}

func (p *Project) dependsOn(from, target string) bool {
	pending := []string{from}
	seen := make(map[string]bool)
	for len(pending) > 0 {
		n := len(pending) - 1
		id := pending[n]
		pending = pending[:n]
		if id == target {
			return true
		}
		if seen[id] {
			continue
		}
		seen[id] = true
		for edge := range p.Tasks[id].Predecessors {
			pending = append(pending, edge)
		}
	}
	return false
}

// The forward pass establishes a finish-to-start order. Its reverse is
// sufficient for every successor to constrain its predecessors' latest starts.
func (p *Project) Plan(start, today int) (Schedule, string) {
	if p == nil {
		return nil, "missing"
	}
	if p.Status != "defining" {
		return nil, "conflict"
	}
	if start < today || start > 365000 {
		return nil, "invalid"
	}
	successors := make(map[string][]string)
	waiting := make(map[string]int)
	order := make([]string, 0, len(p.Tasks))
	for id, t := range p.Tasks {
		waiting[id] = len(t.Predecessors)
		if waiting[id] == 0 {
			order = append(order, id)
		}
		for prev := range t.Predecessors {
			successors[prev] = append(successors[prev], id)
		}
	}
	dates := make(Schedule, len(p.Tasks))
	for i := 0; i < len(order); i++ {
		id := order[i]
		task := p.Tasks[id]
		earliest := start
		for prev := range task.Predecessors {
			earliest = max(earliest, dates[prev].Finish+1)
		}
		dates[id] = Window{Earliest: earliest, Finish: earliest + task.Duration - 1, OriginalBudget: task.Budget}
		for _, next := range successors[id] {
			waiting[next]--
			if waiting[next] == 0 {
				order = append(order, next)
			}
		}
	}
	if len(order) != len(p.Tasks) {
		return nil, "cycle"
	}
	for i := len(order) - 1; i >= 0; i-- {
		id := order[i]
		last := p.Promise - p.Tasks[id].Duration + 1
		for _, next := range successors[id] {
			last = min(last, dates[next].Latest-p.Tasks[id].Duration)
		}
		w := dates[id]
		w.Latest = last
		dates[id] = w
	}
	return dates, "ok"
}

func (p *Project) Freeze(start, today int) string {
	dates, code := p.Plan(start, today)
	if code != "ok" {
		return code
	}
	if len(dates) == 0 {
		return "empty"
	}
	total := 0
	late := false
	for _, w := range dates {
		total += w.OriginalBudget
		late = late || w.Float() < 0
	}
	if total > p.Budget {
		return "budget"
	}
	if late {
		return "late"
	}
	p.Baseline, p.Start, p.Authorized, p.Status = dates, start, total, "scheduled"
	return "ok"
}
