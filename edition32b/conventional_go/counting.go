package main

import (
	"network/wire"
)

type countBook struct {
	Day      int
	Policies map[string]countPolicy
	Lines    map[string]*countLine
	Sheets   map[string]*countSheet
	Bins     map[string]*countBin
	Reports  map[string]countReport
}

type countSheet struct {
	Line, Planner              string
	Opened, Before, Reserved   int
	Status                     string
	Actual, Delta, Value       int
	Cause, Analyst, Supervisor string
	Posted                     int
	Within                     bool
}

func counting(prev []byte, c wire.Command, call wire.Call) ([]byte, wire.Result) {
	b := &countBook{1, map[string]countPolicy{}, map[string]*countLine{}, map[string]*countSheet{}, map[string]*countBin{}, map[string]countReport{}}
	restore(prev, b)
	return commit(prev, b, b.handle(c, call))
}

func (b *countBook) handle(c wire.Command, call wire.Call) wire.Result {
	switch c.Op {
	case "policy", "register", "advance", "due", "open":
		return b.plan(c, call)
	case "observe", "check", "resolve", "tally":
		return b.observe(c)
	case "report", "seal", "classify":
		return b.history(c)
	case "zone":
		if b.Bins[c.ID] != nil {
			return result("duplicate")
		}
		if b.Sheets[c.Ref] == nil {
			return result("missing")
		}
		return b.zone(c)
	case "sheet", "exposure", "post", "submit", "abandon", "approve", "investigate":
		s := b.Sheets[c.ID]
		if s == nil {
			return result("missing")
		}
		switch c.Op {
		case "sheet":
			if c.Version == 1 {
				return row(c.ID, s.Line, s.Planner, s.Opened, s.Before, s.Reserved, s.Status)
			}
			return row(c.ID, s.Line, s.Planner, s.Opened, s.Before, s.Reserved, s.Status, s.Actual, s.Delta, s.Value, s.Cause, s.Analyst, s.Supervisor, s.Posted)
		case "post":
			return b.apply(c.ID, s, call)
		case "exposure":
			x := b.total(c.ID)
			return row(c.ID, x.bins, x.remaining, x.contested, x.resolved, x.quantity)
		default:
			return b.review(c, s)
		}
	}
	return result("unknown")
}

// Replay the original comparison even after a lost acknowledgment.
// Stale is definitive because warehouse checks the journal first.
func (b *countBook) apply(id string, s *countSheet, call wire.Call) wire.Result {
	if s.Status == "applied" {
		return result("ok")
	}
	if s.Status != "approved" {
		return result("conflict")
	}
	l := b.Lines[s.Line]
	p := b.Policies[l.Policy]
	r := contact(call, "warehouse", wire.Command{Op: "adjust", ID: id, Site: l.Site, SKU: p.SKU, Units: s.Actual, Amount: s.Before, Tax: s.Reserved, Actor: s.Supervisor})
	switch r.Code {
	case "ok":
		s.Posted, s.Status = b.Day, "applied"
		l.Open, l.Due = "", b.Day+p.Interval
	case "stale":
		s.Status = "obsolete"
	default:
		return r
	}
	return result("ok")
}
