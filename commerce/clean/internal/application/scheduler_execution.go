package application

import "network/internal/domain"

func (s *Scheduler) next(actor string) (domain.WorkChoice, domain.Fault) {
	w := s.Workers[actor]
	if w == nil {
		return domain.WorkChoice{}, missing
	}
	return w.Choose(actor, s.Today, *s.Lanes[w.Lane], s.Runs, s.Jobs)
}

func (s *Scheduler) claim(c Command) domain.Fault {
	if s.Leases[c.ID] != nil {
		return duplicate
	}
	j := s.Jobs[c.Ref]
	if j == nil {
		return missing
	}
	choice, f := s.next(c.Actor)
	if f != "" {
		return f
	}
	if choice.Job != c.Ref {
		return "priority"
	}
	w := s.Workers[c.Actor]
	s.Leases[c.ID] = j.Claim(c.ID, c.Ref, c.Actor, *w, s.Today, s.Lanes[w.Lane].Duration)
	return ""
}

func (s *Scheduler) execute(c Command, peer WorkExecutor) domain.Fault {
	l := s.Leases[c.ID]
	if l == nil {
		return missing
	}
	if c.Op == "deliver" && l.Status == "done" && l.Worker == c.Actor {
		return ""
	}
	job := s.Jobs[l.Job]
	run := s.Runs[job.Run]
	lane := s.Lanes[run.Lane]
	if c.Op == "reap" {
		if l.Status != "active" {
			return domain.Conflict
		}
		if s.Today <= l.End {
			return "early"
		}
		job.Retry(l, "expired", s.Today, lane.AttemptCap)
		return ""
	}
	w := s.Workers[l.Worker]
	if f := l.Authorize(c.Actor, s.Today, *w); f != "" {
		return f
	}
	switch c.Op {
	case "renew":
		return l.Renew(*w, lane.Duration)
	case "fail":
		if c.Kind != "transient" && c.Kind != "permanent" {
			return domain.Invalid
		}
		job.Retry(l, c.Kind, s.Today, lane.AttemptCap)
	case "deliver":
		// The work remains leased on every unsuccessful or uncertain call.
		if f := peer.Execute(job.Kind, job.Key); f != "" {
			return f
		}
		l.Finish(job, "done", s.Today)
		run.Complete(l.Job, s.Jobs)
	}
	return ""
}
