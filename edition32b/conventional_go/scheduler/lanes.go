package scheduler

import "network/wire"

type lane struct {
	Concurrency, Duration, Attempts, Capacity int
	Paused                                    bool
}

type worker struct {
	Lane, Kind string
	Through    int
	Suspended  bool
}

func (s *scheduler) configure(c wire.Command) wire.Result {
	switch c.Op {
	case "lane":
		if s.Lanes[c.ID] != nil {
			return result("duplicate")
		}
		if c.Units < 1 || c.Units > 100 || c.Day < 1 || c.Day > 30 ||
			c.Amount < 1 || c.Amount > 12 || c.Tax < 1 || c.Tax > 1000 {
			return result("invalid")
		}
		s.Lanes[c.ID] = &lane{Concurrency: c.Units, Duration: c.Day, Attempts: c.Amount, Capacity: c.Tax}
	case "pause", "resume":
		l := s.Lanes[c.ID]
		if l == nil {
			return result("missing")
		}
		paused := c.Op == "pause"
		if l.Paused == paused {
			return result("conflict")
		}
		l.Paused = paused
	case "register":
		if s.Workers[c.ID] != nil {
			return result("duplicate")
		}
		if s.Lanes[c.Ref] == nil {
			return result("missing")
		}
		_, known := actions[c.Kind]
		if (!known && c.Kind != "all") || c.Day < s.Today || c.Day > lastDay {
			return result("invalid")
		}
		s.Workers[c.ID] = &worker{Lane: c.Ref, Kind: c.Kind, Through: c.Day}
	case "suspend", "reinstate":
		w := s.Workers[c.ID]
		if w == nil {
			return result("missing")
		}
		suspended := c.Op == "suspend"
		if w.Suspended == suspended {
			return result("conflict")
		}
		w.Suspended = suspended
	}
	return result("ok")
}
