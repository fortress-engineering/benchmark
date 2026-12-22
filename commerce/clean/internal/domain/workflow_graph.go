package domain

// A run owns all its vertices, including jobs with no prerequisites.
// Edges point from a job to the jobs it requires.
type Dependencies map[string]map[string]bool

func (g Dependencies) Require(job, prerequisite string) Fault {
	if g[job][prerequisite] {
		return "duplicate"
	}
	if job == prerequisite || g.ancestors(prerequisite)[job] {
		return "cycle"
	}
	g[job][prerequisite] = true
	return ""
}

func (g Dependencies) Detach(job, prerequisite string) Fault {
	if !g[job][prerequisite] {
		return "missing"
	}
	delete(g[job], prerequisite)
	return ""
}

func (g Dependencies) ancestors(id string) map[string]bool {
	seen := make(map[string]bool)
	var visit func(string)
	visit = func(node string) {
		for parent := range g[node] {
			if !seen[parent] {
				seen[parent] = true
				visit(parent)
			}
		}
	}
	visit(id)
	return seen
}

type JobMetrics struct{ Direct, Ancestors, Depth, Descendants int }
type WorkflowPlan map[string]JobMetrics

// Compute depth once per vertex. Count each ancestor pair once even when
// redundant edges and reconverging branches imply many possible paths.
func (g Dependencies) depths() map[string]int {
	depths := make(map[string]int)
	var depth func(string) int
	depth = func(id string) int {
		if n, ok := depths[id]; ok {
			return n
		}
		longest := 0
		for parent := range g[id] {
			longest = max(longest, 1+depth(parent))
		}
		depths[id] = longest
		return longest
	}
	for id := range g {
		depth(id)
	}
	return depths
}

func (g Dependencies) Plan() WorkflowPlan {
	plan := make(WorkflowPlan)
	for id, depth := range g.depths() {
		plan[id] = JobMetrics{Depth: depth, Direct: len(g[id])}
	}
	for id := range g {
		ancestors := g.ancestors(id)
		job := plan[id]
		job.Ancestors = len(ancestors)
		plan[id] = job
		for parent := range ancestors {
			p := plan[parent]
			p.Descendants++
			plan[parent] = p
		}
	}
	return plan
}

type JobImpact struct {
	Status          string
	Depth, Blocking int
}
type WorkflowImpact map[string]JobImpact

func (g Dependencies) Blocking(id string, jobs WorkItems) int {
	n := 0
	for parent := range g[id] {
		if jobs[parent].Status != "succeeded" {
			n++
		}
	}
	return n
}

func (g Dependencies) Impact(id string, jobs WorkItems) WorkflowImpact {
	successors := make(Dependencies)
	for child, parents := range g {
		for parent := range parents {
			if successors[parent] == nil {
				successors[parent] = make(map[string]bool)
			}
			successors[parent][child] = true
		}
	}
	depths := g.depths()
	affected := make(WorkflowImpact)
	for child := range successors.ancestors(id) {
		affected[child] = JobImpact{jobs[child].Status, depths[child], g.Blocking(child, jobs)}
	}
	return affected
}
