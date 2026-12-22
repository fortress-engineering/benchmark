package dispatch

import (
	"network/decision"
	"network/workflow"
)

type Candidate struct {
	Job          string
	Score, Ready int
}

func (c Candidate) outranks(best Candidate) bool {
	if c.Score != best.Score {
		return c.Score > best.Score
	}
	if c.Ready != best.Ready {
		return c.Ready < best.Ready
	}
	return c.Job < best.Job
}

func (b Board) available(id string, today int) decision.Code {
	w := b.Workers[id]
	if w == nil {
		return decision.Missing
	}
	if w.Suspended || w.Through < today {
		return decision.Forbidden
	}
	l := b.Lanes[w.Lane]
	if l.Paused {
		return "paused"
	}
	held := 0
	for _, grant := range b.Leases {
		if grant.Status != "active" {
			continue
		}
		// The recorded end fences execution. Only an explicit release frees space.
		if grant.Worker == id {
			return "busy"
		}
		if b.Workers[grant.Worker].Lane == w.Lane {
			held++
		}
	}
	if held >= l.Concurrency {
		return "capacity"
	}
	return decision.OK
}

func (b Board) Next(worker string, today int, c workflow.Catalog) (Candidate, decision.Code) {
	var best Candidate
	if d := b.available(worker, today); d != decision.OK {
		return best, d
	}
	w := b.Workers[worker]
	for _, r := range c.Runs {
		if r.Status != "active" || r.Lane != w.Lane {
			continue
		}
		for id, j := range r.Jobs {
			if j.Status != "waiting" || j.Ready > today || (w.Kind != "all" && w.Kind != j.Kind) || r.Blocking(j) > 0 {
				continue
			}
			candidate := Candidate{id, j.Priority + (today-j.Ready)/3, j.Ready}
			if candidate.outranks(best) {
				best = candidate
			}
		}
	}
	if best.Job == "" {
		return best, "empty"
	}
	return best, decision.OK
}

func (b Board) Claim(id, job, worker string, today int, c workflow.Catalog) decision.Code {
	if b.Leases[id] != nil {
		return decision.Duplicate
	}
	_, j := c.Lookup(job)
	if j == nil {
		return decision.Missing
	}
	winner, d := b.Next(worker, today, c)
	if d != decision.OK {
		return d
	}
	if winner.Job != job {
		return "priority"
	}
	w := b.Workers[worker]
	end := min(today+b.Lanes[w.Lane].Duration-1, w.Through)
	b.Leases[id] = &Lease{Job: job, Worker: worker, Start: today, End: end, Status: "active"}
	j.Start(id, worker)
	return decision.OK
}
