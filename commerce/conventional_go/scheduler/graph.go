package scheduler

import (
	"fmt"
	"math/big"
	"slices"

	"network/wire"
)

func (s *scheduler) editEdge(c wire.Command) wire.Result {
	j, parent := s.Jobs[c.ID], s.Jobs[c.Ref]
	if j == nil || parent == nil {
		return result("missing")
	}
	if s.Runs[j.Run].Status != "draft" {
		return result("conflict")
	}
	if j.Run != parent.Run {
		return result("mismatch")
	}
	i := slices.Index(j.Requires, c.Ref)
	if c.Op == "detach" {
		if i < 0 {
			return result("missing")
		}
		j.Requires = slices.Delete(j.Requires, i, i+1)
		return result("ok")
	}
	if i >= 0 {
		return result("duplicate")
	}
	if s.reaches(c.Ref, c.ID, make(map[string]bool)) {
		return result("cycle")
	}
	j.Requires = append(j.Requires, c.Ref)
	return result("ok")
}

func (s *scheduler) reaches(from, target string, seen map[string]bool) bool {
	if from == target {
		return true
	}
	if seen[from] {
		return false
	}
	seen[from] = true
	for _, id := range s.Jobs[from].Requires {
		if s.reaches(id, target, seen) {
			return true
		}
	}
	return false
}

func (s *scheduler) blocking(j *job) int {
	n := 0
	for _, id := range j.Requires {
		if s.Jobs[id].Status != "succeeded" {
			n++
		}
	}
	return n
}

// Bit i represents r.Jobs[i]. Unioning the predecessor sets counts shared
// ancestors only once, even when a draft contains redundant edges.
type ancestry struct {
	parents big.Int
	depth   int
}

func (s *scheduler) analyze(r *run) []ancestry {
	index := make(map[string]int, len(r.Jobs))
	for i, id := range r.Jobs {
		index[id] = i
	}
	graph := make([]ancestry, len(r.Jobs))
	visited := make([]bool, len(r.Jobs))
	var visit func(int)
	visit = func(i int) {
		if visited[i] {
			return
		}
		node := &graph[i]
		for _, id := range s.Jobs[r.Jobs[i]].Requires {
			p := index[id]
			visit(p)
			node.parents.Or(&node.parents, &graph[p].parents)
			node.parents.SetBit(&node.parents, p, 1)
			node.depth = max(node.depth, 1+graph[p].depth)
		}
		visited[i] = true
	}
	for i := range graph {
		visit(i)
	}
	return graph
}

func (s *scheduler) plan(r *run) wire.Result {
	graph := s.analyze(r)
	ancestors := make([]int, len(graph))
	descendants := make([]int, len(graph))
	for i := range graph {
		for p := 0; p < graph[i].parents.BitLen(); p++ {
			if graph[i].parents.Bit(p) != 0 {
				ancestors[i]++
				descendants[p]++
			}
		}
	}
	rows := make(map[string]string, len(graph))
	for i, id := range r.Jobs {
		rows[id] = fmt.Sprintf("%d:%d:%d:%d", len(s.Jobs[id].Requires), ancestors[i], graph[i].depth, descendants[i])
	}
	return wire.Result{Code: "ok", Rows: rows}
}

func (s *scheduler) impact(r *run, id string) wire.Result {
	rows := make(map[string]string)
	graph := s.analyze(r)
	source := slices.Index(r.Jobs, id)
	for i, key := range r.Jobs {
		if graph[i].parents.Bit(source) != 0 {
			j := s.Jobs[key]
			rows[key] = fmt.Sprintf("%s:%d:%d", j.Status, graph[i].depth, s.blocking(j))
		}
	}
	return wire.Result{Code: "ok", Rows: rows}
}
