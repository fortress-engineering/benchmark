package application

import "network/internal/domain"

type KeyedCommand struct {
	Command
	Key string
}

// A peer action addresses an independently idempotent intent by its original key.
type WorkExecutor interface {
	Execute(kind domain.WorkAction, key string) domain.Fault
}

type Scheduler struct {
	Today      int
	Lanes      map[string]*domain.WorkLane
	Runs       map[string]*domain.Workflow
	Jobs       domain.WorkItems
	Workers    map[string]*domain.Worker
	Leases     map[string]*domain.WorkLease
	Statements map[string]*domain.LaneHistory
}

func NewScheduler() *Scheduler {
	return &Scheduler{
		Today:      1,
		Lanes:      make(map[string]*domain.WorkLane),
		Runs:       make(map[string]*domain.Workflow),
		Jobs:       make(domain.WorkItems),
		Workers:    make(map[string]*domain.Worker),
		Leases:     make(map[string]*domain.WorkLease),
		Statements: make(map[string]*domain.LaneHistory),
	}
}

func (s *Scheduler) Handle(c KeyedCommand, peer WorkExecutor) Result {
	switch c.Op {
	case "advance":
		if c.Day <= s.Today || c.Day > domain.LastWorkDay {
			return outcome("stale")
		}
		s.Today = c.Day
		return Result{}
	case "lane", "pause", "resume", "register", "suspend", "reinstate":
		return outcome(s.configure(c.Command))
	case "run", "task", "depend", "detach", "publish", "cancel":
		return outcome(s.plan(c))
	case "claim":
		return outcome(s.claim(c.Command))
	case "renew", "deliver", "fail", "reap":
		return outcome(s.execute(c.Command, peer))
	case "redrive":
		j := s.Jobs[c.ID]
		if j == nil {
			return outcome(missing)
		}
		return outcome(j.Redrive(*s.Runs[j.Run], c.Actor, s.Today, c.Day))
	case "snapshot":
		return outcome(s.snapshot(c.ID, c.Ref))
	default:
		return s.report(c.Command)
	}
}

func (s *Scheduler) configure(c Command) domain.Fault {
	switch c.Op {
	case "lane":
		if s.Lanes[c.ID] != nil {
			return duplicate
		}
		l := &domain.WorkLane{Concurrency: c.Units, Duration: c.Day, AttemptCap: c.Amount, Capacity: c.Tax}
		if !l.Valid() {
			return domain.Invalid
		}
		s.Lanes[c.ID] = l
	case "pause", "resume":
		l := s.Lanes[c.ID]
		if l == nil {
			return missing
		}
		pause := c.Op == "pause"
		if l.Paused == pause {
			return domain.Conflict
		}
		l.Paused = pause
	case "register":
		if s.Workers[c.ID] != nil {
			return duplicate
		}
		if s.Lanes[c.Ref] == nil {
			return missing
		}
		kind := domain.WorkAction(c.Kind)
		if (!kind.Valid() && kind != "all") || c.Day < s.Today {
			return domain.Invalid
		}
		s.Workers[c.ID] = &domain.Worker{Lane: c.Ref, Kind: kind, Through: c.Day}
	case "suspend", "reinstate":
		w := s.Workers[c.ID]
		if w == nil {
			return missing
		}
		suspend := c.Op == "suspend"
		if w.Suspended == suspend {
			return domain.Conflict
		}
		w.Suspended = suspend
	}
	return ""
}
