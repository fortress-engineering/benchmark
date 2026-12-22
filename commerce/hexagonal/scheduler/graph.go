package scheduler

import (
	"math/big"
	"network/application"
)

func (o *Office) Dependency(id, prerequisite string, detach bool) application.Status {
	job, prior := o.Jobs[id], o.Jobs[prerequisite]
	if job == nil || prior == nil {
		return application.Missing
	}
	if o.Runs[job.Run].Status != "draft" {
		return application.Conflict
	}
	if job.Run != prior.Run {
		return "mismatch"
	}
	if detach {
		if !job.Requires[prerequisite] {
			return application.Missing
		}
		delete(job.Requires, prerequisite)
		return application.OK
	}
	if job.Requires[prerequisite] {
		return application.Duplicate
	}
	if o.reaches(prerequisite, id, make(map[string]bool)) {
		return "cycle"
	}
	job.Requires[prerequisite] = true
	return application.OK
}

func (o *Office) reaches(from, target string, seen map[string]bool) bool {
	if from == target {
		return true
	}
	if seen[from] {
		return false
	}
	seen[from] = true
	for prior := range o.Jobs[from].Requires {
		if o.reaches(prior, target, seen) {
			return true
		}
	}
	return false
}

func (o *Office) blocking(j *Job) int {
	n := 0
	for prior := range j.Requires {
		if o.Jobs[prior].Status != "succeeded" {
			n++
		}
	}
	return n
}

type Position struct{ Direct, Ancestors, Depth, Descendants int }
type Consequence struct {
	Status          string
	Depth, Blocking int
}

// Index each job by its stable position in the run. Union of ancestor
// bitsets counts each shared predecessor once, even in a diamond.
type ancestry struct {
	members big.Int
	depth   int
}

func (o *Office) analyze(r *Run) map[string]*ancestry {
	index := make(map[string]int, len(r.Jobs))
	for i, id := range r.Jobs {
		index[id] = i
	}
	memo := make(map[string]*ancestry, len(index))
	var visit func(string) *ancestry
	visit = func(id string) *ancestry {
		if a := memo[id]; a != nil {
			return a
		}
		a := new(ancestry)
		for prior := range o.Jobs[id].Requires {
			p := visit(prior)
			a.members.Or(&a.members, &p.members)
			a.members.SetBit(&a.members, index[prior], 1)
			a.depth = max(a.depth, p.depth+1)
		}
		memo[id] = a
		return a
	}
	for _, id := range r.Jobs {
		visit(id)
	}
	return memo
}

func (o *Office) Plan(r *Run) map[string]*Position {
	plan := make(map[string]*Position)
	ancestryByJob := o.analyze(r)
	for id, a := range ancestryByJob {
		plan[id] = &Position{Direct: len(o.Jobs[id].Requires), Depth: a.depth}
	}
	for id, a := range ancestryByJob {
		for i, prior := range r.Jobs {
			if a.members.Bit(i) != 0 {
				plan[id].Ancestors++
				plan[prior].Descendants++
			}
		}
	}
	return plan
}

func (o *Office) Impact(id string) map[string]Consequence {
	r := o.Runs[o.Jobs[id].Run]
	index := 0
	for i, key := range r.Jobs {
		if key == id {
			index = i
			break
		}
	}
	result := make(map[string]Consequence)
	for key, a := range o.analyze(r) {
		if a.members.Bit(index) != 0 {
			j := o.Jobs[key]
			result[key] = Consequence{j.Status, a.depth, o.blocking(j)}
		}
	}
	return result
}
