package subscription

import "network/wire"

type event struct {
	Contract                       string
	Cycle, Day, Original, Adjusted int
}

type adjustment struct {
	Event, Actor string
	Units        int
}

func (s *state) meter(c wire.Command) wire.Result {
	switch c.Op {
	case "reading":
		e := s.Events[c.ID]
		if e == nil {
			return result("missing")
		}
		return row(c.ID, e.Contract, e.Cycle, e.Day, e.Original, e.Adjusted)
	case "event":
		if e := s.Events[c.ID]; e != nil {
			if e.Contract == c.Ref && e.Original == c.Units && e.Day == c.Day {
				return result("ok")
			}
			return result("conflict")
		}
		sub := s.Contracts[c.Ref]
		if sub == nil {
			return result("missing")
		}
		if sub.Status != "active" {
			return result("conflict")
		}
		period := &sub.Cycle
		if c.Day < period.Start || c.Day > period.End || c.Day > s.Today {
			return result("window")
		}
		if c.Units < 1 || c.Units > 1_000_000 {
			return result("invalid")
		}
		if !s.Plans[period.Plan].fits(period.Units + c.Units) {
			return result("ceiling")
		}
		s.Events[c.ID] = &event{Contract: c.Ref, Cycle: period.Number, Day: c.Day, Original: c.Units, Adjusted: c.Units}
		period.Units += c.Units
	case "adjust":
		if _, ok := s.Adjustments[c.ID]; ok {
			return result("duplicate")
		}
		e := s.Events[c.Ref]
		if e == nil {
			return result("missing")
		}
		sub := s.Contracts[e.Contract]
		if sub.Status != "active" || sub.Cycle.Number != e.Cycle {
			return result("conflict")
		}
		if sub.Owner == c.Actor {
			return result("forbidden")
		}
		if c.Units == 0 || c.Units < -1_000_000 || c.Units > 1_000_000 || e.Adjusted+c.Units < 0 {
			return result("invalid")
		}
		if !s.Plans[sub.Cycle.Plan].fits(sub.Cycle.Units + c.Units) {
			return result("ceiling")
		}
		s.Adjustments[c.ID] = adjustment{Event: c.Ref, Actor: c.Actor, Units: c.Units}
		sub.Cycle.Units += c.Units
		e.Adjusted += c.Units
	}
	return result("ok")
}
