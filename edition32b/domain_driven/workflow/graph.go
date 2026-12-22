package workflow

import (
	"math/big"
	"network/decision"
)

func (c Catalog) Dependency(id, prerequisite string, remove bool) decision.Code {
	r, j := c.Lookup(id)
	other, _ := c.Lookup(prerequisite)
	if r == nil || other == nil {
		return decision.Missing
	}
	if r.Status != "draft" {
		return decision.Conflict
	}
	if other != r {
		return "mismatch"
	}
	if remove {
		if !j.Requires[prerequisite] {
			return decision.Missing
		}
		delete(j.Requires, prerequisite)
		return decision.OK
	}
	if j.Requires[prerequisite] {
		return decision.Duplicate
	}
	if r.reaches(prerequisite, id, map[string]bool{}) {
		return "cycle"
	}
	j.Requires[prerequisite] = true
	return decision.OK
}

// A proposed edge only needs one reachability check. Do not materialize
// the full closure while the owner is still editing the plan.
func (r *Run) reaches(from, to string, visited map[string]bool) bool {
	if from == to {
		return true
	}
	if visited[from] {
		return false
	}
	visited[from] = true
	for p := range r.Jobs[from].Requires {
		if r.reaches(p, to, visited) {
			return true
		}
	}
	return false
}

func (r *Run) Blocking(j *Job) int {
	n := 0
	for p := range j.Requires {
		if r.Jobs[p].Status != "succeeded" {
			n++
		}
	}
	return n
}

type Position struct{ Direct, Ancestors, Depth, Descendants int }

// Each bit identifies a job within this read only. Union makes shared
// ancestors count once through diamonds and explicit redundant edges.
// A nonempty focus restricts the result to its strict successors.
func (r *Run) Plan(focus string) map[string]Position {
	index := make(map[string]int, len(r.Jobs))
	for id := range r.Jobs {
		index[id] = len(index)
	}
	ancestors := map[string]*big.Int{}
	depth := map[string]int{}
	var visit func(string) *big.Int
	visit = func(id string) *big.Int {
		if a := ancestors[id]; a != nil {
			return a
		}
		a := new(big.Int)
		for p := range r.Jobs[id].Requires {
			a.Or(a, visit(p))
			a.SetBit(a, index[p], 1)
			depth[id] = max(depth[id], depth[p]+1)
		}
		ancestors[id] = a
		return a
	}
	descendants := map[string]int{}
	totals := map[string]int{}
	for id := range r.Jobs {
		a := visit(id)
		for p, bit := range index {
			if a.Bit(bit) != 0 {
				descendants[p]++
				totals[id]++
			}
		}
	}
	result := map[string]Position{}
	for id, j := range r.Jobs {
		if focus == "" || ancestors[id].Bit(index[focus]) != 0 {
			result[id] = Position{len(j.Requires), totals[id], depth[id], descendants[id]}
		}
	}
	return result
}
