package scheduler

import "network/wire"

type lease struct {
	Job, Worker         string
	Start, End, Renewed int
	Status              string
	Finished            int
}

func (s *scheduler) claim(c wire.Command) wire.Result {
	if s.Leases[c.ID] != nil {
		return result("duplicate")
	}
	j := s.Jobs[c.Ref]
	if j == nil {
		return result("missing")
	}
	best, code := s.next(c.Actor)
	if code != "ok" {
		return result(code)
	}
	if c.Ref != best.id {
		return result("priority")
	}
	w := s.Workers[c.Actor]
	end := min(s.Today+s.Lanes[w.Lane].Duration-1, w.Through)
	s.Leases[c.ID] = &lease{Job: c.Ref, Worker: c.Actor, Start: s.Today, End: end, Status: "active"}
	j.Status = "leased"
	j.Lease = c.ID
	j.LastWorker = c.Actor
	j.Attempts++
	return result("ok")
}

func (s *scheduler) manageLease(c wire.Command, call wire.Call) wire.Result {
	l := s.Leases[c.ID]
	if l == nil {
		return result("missing")
	}
	if c.Op == "lease" {
		return row(c.ID, l.Job, l.Worker, l.Start, l.End, l.Renewed, l.Status, l.Finished)
	}
	if c.Op == "deliver" && l.Status == "done" && l.Worker == c.Actor {
		return result("ok")
	}
	if l.Status != "active" {
		return result("conflict")
	}
	if c.Op == "reap" {
		if s.Today <= l.End {
			return result("early")
		}
		return s.fail(l, "expired")
	}
	if c.Actor != l.Worker {
		return result("forbidden")
	}
	if s.Today > l.End {
		return result("expired")
	}
	w := s.Workers[l.Worker]
	if w.Suspended {
		return result("forbidden")
	}

	switch c.Op {
	case "renew":
		if l.Renewed != 0 {
			return result("limit")
		}
		end := min(l.End+s.Lanes[w.Lane].Duration, w.Through)
		if end == l.End {
			return result("horizon")
		}
		l.End = end
		l.Renewed = 1
		return result("ok")
	case "fail":
		if c.Kind != "transient" && c.Kind != "permanent" {
			return result("invalid")
		}
		return s.fail(l, c.Kind)
	case "deliver":
		return s.deliver(l, call)
	}
	return result("unknown")
}

func (s *scheduler) finish(l *lease, outcome string) {
	l.Status = outcome
	l.Finished = s.Today
	s.Jobs[l.Job].Lease = ""
}
