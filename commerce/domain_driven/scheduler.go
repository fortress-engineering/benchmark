package main

import (
	"network/decision"
	"network/dispatch"
	"network/wire"
	"network/workflow"
)

func init() { wire.Register("scheduler", scheduler) }

type schedulerOffice struct {
	Today   int
	Catalog workflow.Catalog
	Board   dispatch.Board
}

func scheduler(previous []byte, c wire.Command, call wire.Call) ([]byte, wire.Result) {
	s := schedulerOffice{1, workflow.New(), dispatch.New()}
	restore(previous, &s)
	if r, ok := s.read(c); ok {
		return previous, r
	}
	d := s.execute(c, commercialActions{gateway{call}})
	return commit(previous, &s, answer(d))
}

func (s *schedulerOffice) execute(c wire.Command, peer dispatch.Executor) decision.Code {
	b, r, today := s.Board, s.Catalog, s.Today
	id, ref, actor := c.ID, c.Ref, c.Actor
	switch c.Op {
	case "advance":
		if c.Day <= today || c.Day > 365000 {
			return "stale"
		}
		s.Today = c.Day
		return decision.OK
	case "lane":
		return b.Create(id, dispatch.Lane{Concurrency: c.Units, Duration: c.Day, Attempts: c.Amount, Capacity: c.Tax})
	case "pause", "resume":
		return b.Lanes[id].Pause(c.Op == "pause")
	case "run":
		return r.Draft(id, ref, actor, b.Lanes[ref] != nil)
	case "task":
		limit := 0
		if run := r.Runs[ref]; run != nil {
			limit = b.Lanes[run.Lane].Capacity
		}
		return r.Add(id, ref, workflow.Action{Kind: c.Kind, Key: c.Key}, c.Amount, c.Day, today, limit)
	case "depend", "detach":
		return r.Dependency(id, ref, c.Op == "detach")
	case "publish":
		return r.Runs[id].Publish(actor)
	case "cancel":
		return r.Runs[id].Cancel(actor)
	case "register":
		return b.Register(id, ref, c.Kind, c.Day, today)
	case "suspend", "reinstate":
		return b.Workers[id].Suspend(c.Op == "suspend")
	case "claim":
		return b.Claim(id, ref, actor, today, r)
	case "renew":
		return b.Renew(id, actor, today)
	case "deliver":
		return b.Deliver(id, actor, today, r, peer)
	case "fail":
		return b.Fail(id, actor, c.Kind, today, r)
	case "reap":
		return b.Reap(id, today, r)
	case "redrive":
		return r.Redrive(id, actor, c.Day, today)
	case "snapshot":
		return b.Snapshot(id, ref, today, r)
	}
	return decision.Unknown
}
