package scheduler

type candidate struct {
	id           string
	score, ready int
}

func (c candidate) outranks(other candidate) bool {
	if c.score != other.score {
		return c.score > other.score
	}
	if c.ready != other.ready {
		return c.ready < other.ready
	}
	return c.id < other.id
}

// Both the preview and the claim evaluate this ordering on the current
// snapshot. Time alone never frees a worker or a concurrency slot.
func (s *scheduler) next(workerID string) (candidate, string) {
	var best candidate
	w := s.Workers[workerID]
	if w == nil {
		return best, "missing"
	}
	if w.Suspended || s.Today > w.Through {
		return best, "forbidden"
	}
	l := s.Lanes[w.Lane]
	if l.Paused {
		return best, "paused"
	}
	occupied := 0
	for _, lease := range s.Leases {
		if lease.Status != "active" {
			continue
		}
		if lease.Worker == workerID {
			return best, "busy"
		}
		if s.Workers[lease.Worker].Lane == w.Lane {
			occupied++
		}
	}
	if occupied >= l.Concurrency {
		return best, "capacity"
	}
	for id, j := range s.Jobs {
		if j.Status != "waiting" || j.Ready > s.Today || (w.Kind != "all" && w.Kind != j.Kind) {
			continue
		}
		r := s.Runs[j.Run]
		if r.Status != "active" || r.Lane != w.Lane || s.blocking(j) > 0 {
			continue
		}
		c := candidate{id: id, score: j.Priority + (s.Today-j.Ready)/3, ready: j.Ready}
		if c.outranks(best) {
			best = c
		}
	}
	if best.id == "" {
		return best, "empty"
	}
	return best, "ok"
}
