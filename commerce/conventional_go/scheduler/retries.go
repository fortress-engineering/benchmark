package scheduler

import "network/wire"

func (s *scheduler) fail(l *lease, reason string) wire.Result {
	s.finish(l, reason)
	j := s.Jobs[l.Job]
	lane := s.Lanes[s.Runs[j.Run].Lane]
	if reason == "permanent" || j.Attempts >= lane.Attempts {
		j.Status = "dead"
	} else {
		j.Status = "waiting"
		// Preserve a due date beyond the final clock tick.
		j.Ready = s.Today + min(30, 1<<(j.Attempts-1))
	}
	return result("ok")
}

func (s *scheduler) redrive(j *job, c wire.Command) wire.Result {
	r := s.Runs[j.Run]
	if j.Status != "dead" || r.Status != "active" {
		return result("conflict")
	}
	if c.Actor == r.Owner || c.Actor == j.LastWorker {
		return result("forbidden")
	}
	if c.Day < s.Today || c.Day > lastDay {
		return result("invalid")
	}
	j.Status = "waiting"
	j.Ready = c.Day
	j.Attempts = 0
	j.Redrives++
	return result("ok")
}
