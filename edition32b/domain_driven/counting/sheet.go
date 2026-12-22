package counting

import "network/decision"

type Baseline struct{ Before, Reserved int }

type Sheet struct {
	Line, Planner string
	Opened        int
	Baseline
	Status string
	Bins   map[string]*Bin
	Variance
	Cause, Analyst, Supervisor string
	Posted                     int
}

func (p Program) Open(id, line, planner string, today int, stock Warehouse) decision.Code {
	if p.Sheets[id] != nil {
		return decision.Duplicate
	}
	l := p.Lines[line]
	if l == nil {
		return decision.Missing
	}
	if l.Open != "" {
		return "busy"
	}
	baseline, d := stock.Observe(l.Site, l.Policy.SKU)
	if d != decision.OK {
		return d
	}
	p.Sheets[id] = &Sheet{Line: line, Planner: planner, Opened: today, Baseline: baseline, Status: "counting", Bins: map[string]*Bin{}}
	l.Open = id
	return decision.OK
}

func (p Program) Submit(id, actor string) decision.Code {
	s := p.Sheets[id]
	if s == nil {
		return decision.Missing
	}
	if s.Status != "counting" {
		return decision.Conflict
	}
	if actor != s.Planner {
		return decision.Forbidden
	}
	e := s.Exposure()
	if e.Bins == 0 {
		return "empty"
	}
	if e.Unfinished > 0 {
		return "pending"
	}
	if e.Units > 1000000 {
		return decision.Invalid
	}
	if e.Units < s.Reserved {
		return "shortage"
	}
	s.Variance = p.Lines[s.Line].Policy.Value(s.Before, e.Units)
	s.Status = "submitted"
	if !s.Within {
		s.Status = "exceptional"
	}
	return decision.OK
}

func (s *Sheet) independent(actor string) bool {
	if actor == s.Planner || actor == s.Analyst {
		return false
	}
	for _, bin := range s.Bins {
		if bin.participated(actor) {
			return false
		}
	}
	return true
}

func (s *Sheet) Investigate(actor, cause string) decision.Code {
	if s == nil {
		return decision.Missing
	}
	if s.Status != "exceptional" {
		return decision.Conflict
	}
	if !s.independent(actor) {
		return decision.Forbidden
	}
	switch cause {
	case "loss":
		if s.Delta >= 0 {
			return "mismatch"
		}
	case "surplus":
		if s.Delta <= 0 {
			return "mismatch"
		}
	case "mispick":
	default:
		return decision.Invalid
	}
	s.Analyst, s.Cause, s.Status = actor, cause, "submitted"
	return decision.OK
}

func (s *Sheet) Approve(actor string) decision.Code {
	if s == nil {
		return decision.Missing
	}
	if s.Status != "submitted" {
		return decision.Conflict
	}
	if !s.independent(actor) {
		return decision.Forbidden
	}
	s.Supervisor, s.Status = actor, "approved"
	return decision.OK
}

func (p Program) Abandon(id, actor string) decision.Code {
	s := p.Sheets[id]
	if s == nil {
		return decision.Missing
	}
	switch s.Status {
	case "counting", "submitted", "exceptional", "obsolete":
	default:
		return decision.Conflict
	}
	if actor != s.Planner {
		return decision.Forbidden
	}
	s.Status = "abandoned"
	p.Lines[s.Line].Open = ""
	return decision.OK
}
