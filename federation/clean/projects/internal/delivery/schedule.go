// Package delivery owns the construction schedule and performance rules.
package delivery

type Window struct {
	Earliest, Finish, Latest int
}

func (w Window) Float() int { return w.Latest - w.Earliest }

type Schedule map[string]Window

// Follow prerequisite links in the proposed direction. A shared ancestor
// only needs visiting once even if many paths lead to it.
func (a *Activity) Require(id, prerequisite string, activities map[string]*Activity) string {
	if a.Requires[prerequisite] {
		return "duplicate"
	}
	seen := map[string]bool{}
	stack := []string{prerequisite}
	for len(stack) > 0 {
		last := len(stack) - 1
		node := stack[last]
		stack = stack[:last]
		if node == id {
			return "cycle"
		}
		if seen[node] {
			continue
		}
		seen[node] = true
		for parent := range activities[node].Requires {
			stack = append(stack, parent)
		}
	}
	a.Requires[prerequisite] = true
	return ""
}

func (a *Activity) Detach(prerequisite string) string {
	if !a.Requires[prerequisite] {
		return "missing"
	}
	delete(a.Requires, prerequisite)
	return ""
}

// Plan processes each activity when all prerequisites have finished.
// The reverse traversal propagates latest starts without a second graph.
func (p *Project) Plan(start int, activities map[string]*Activity) Schedule {
	order := []string{}
	successors := map[string][]string{}
	remaining := map[string]int{}
	schedule := Schedule{}
	for _, id := range p.Tasks {
		task := activities[id]
		schedule[id] = Window{Earliest: start, Latest: p.Promise - task.Duration + 1}
		remaining[id] = len(task.Requires)
		if remaining[id] == 0 {
			order = append(order, id)
		}
		for parent := range task.Requires {
			successors[parent] = append(successors[parent], id)
		}
	}
	for i := 0; i < len(order); i++ {
		id := order[i]
		w := schedule[id]
		w.Finish = w.Earliest + activities[id].Duration - 1
		schedule[id] = w
		for _, child := range successors[id] {
			next := schedule[child]
			next.Earliest = max(next.Earliest, w.Finish+1)
			schedule[child] = next
			remaining[child]--
			if remaining[child] == 0 {
				order = append(order, child)
			}
		}
	}
	if len(order) != len(p.Tasks) {
		panic("invalid activity graph")
	}
	for i := len(order) - 1; i >= 0; i-- {
		id := order[i]
		for parent := range activities[id].Requires {
			prior := schedule[parent]
			prior.Latest = min(prior.Latest, schedule[id].Latest-activities[parent].Duration)
			schedule[parent] = prior
		}
	}
	return schedule
}

func (p *Project) Freeze(start int, plan Schedule, activities map[string]*Activity) string {
	if len(plan) == 0 {
		return "empty"
	}
	cost := 0
	for id := range plan {
		cost += activities[id].Budget
	}
	if cost > p.Budget {
		return "budget"
	}
	for _, window := range plan {
		if window.Float() < 0 {
			return "late"
		}
	}
	p.Status, p.Start, p.Baseline, p.Authorized = "scheduled", start, plan, cost
	return ""
}
