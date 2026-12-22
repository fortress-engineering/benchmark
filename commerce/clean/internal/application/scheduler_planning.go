package application

import "network/internal/domain"

func (s *Scheduler) plan(c KeyedCommand) domain.Fault {
	switch c.Op {
	case "run":
		if s.Runs[c.ID] != nil {
			return duplicate
		}
		if s.Lanes[c.Ref] == nil {
			return missing
		}
		s.Runs[c.ID] = &domain.Workflow{Lane: c.Ref, Owner: c.Actor, Status: "draft", Graph: make(domain.Dependencies)}
		return ""
	case "task":
		if s.Jobs[c.ID] != nil {
			return duplicate
		}
		r := s.Runs[c.Ref]
		if r == nil {
			return missing
		}
		item := &domain.WorkItem{Run: c.Ref, Kind: domain.WorkAction(c.Kind), Key: c.Key, Priority: c.Amount, Ready: c.Day}
		return r.Add(c.ID, item, s.Jobs, s.Today, s.Lanes[r.Lane].Capacity)
	case "depend", "detach":
		job, pre := s.Jobs[c.ID], s.Jobs[c.Ref]
		if job == nil || pre == nil {
			return missing
		}
		r := s.Runs[job.Run]
		if r.Status != "draft" {
			return domain.Conflict
		}
		if job.Run != pre.Run {
			return "mismatch"
		}
		if c.Op == "detach" {
			return r.Graph.Detach(c.ID, c.Ref)
		}
		return r.Graph.Require(c.ID, c.Ref)
	case "publish", "cancel":
		r := s.Runs[c.ID]
		if r == nil {
			return missing
		}
		if c.Op == "publish" {
			return r.Publish(c.Actor)
		}
		return r.Cancel(c.Actor, s.Jobs)
	}
	return unknown
}
