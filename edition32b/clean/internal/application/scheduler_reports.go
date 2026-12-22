package application

import "network/internal/domain"

func (s *Scheduler) snapshot(id, lane string) domain.Fault {
	if s.Statements[id] != nil {
		return duplicate
	}
	if s.Lanes[lane] == nil {
		return missing
	}
	h := &domain.LaneHistory{Lane: lane, Day: s.Today}
	for _, l := range s.Leases {
		if s.Runs[s.Jobs[l.Job].Run].Lane == lane {
			h.Include(*l)
		}
	}
	for _, j := range s.Jobs {
		if j.Status == "dead" && s.Runs[j.Run].Lane == lane {
			h.Dead++
		}
	}
	s.Statements[id] = h
	return ""
}

func (s *Scheduler) report(c Command) Result {
	id := c.ID
	switch c.Op {
	case "job":
		return read(id, s.Jobs[id])
	case "lease":
		return read(id, s.Leases[id])
	case "history":
		return read(id, s.Statements[id])
	case "plan", "progress":
		r := s.Runs[id]
		if r == nil {
			return outcome(missing)
		}
		if c.Op == "plan" {
			return Result{View: r.Graph.Plan()}
		}
		return Result{Key: id, View: r.Progress(s.Jobs)}
	case "impact":
		j := s.Jobs[id]
		if j == nil {
			return outcome(missing)
		}
		return Result{View: s.Runs[j.Run].Graph.Impact(id, s.Jobs)}
	case "next":
		choice, f := s.next(id)
		if f != "" {
			return outcome(f)
		}
		return Result{Key: id, View: choice}
	}
	return outcome(unknown)
}
