package application

import "network/internal/domain"

type CountingOffice struct {
	Today    int
	Policies map[string]*domain.CountPolicy
	Lines    map[string]*domain.CountLine
	Sheets   map[string]*domain.CountSheet
	BinSheet map[string]string
	Audits   map[string]*domain.CountAudit
}

func NewCountingOffice() *CountingOffice {
	return &CountingOffice{
		Today:    1,
		Policies: make(map[string]*domain.CountPolicy),
		Lines:    make(map[string]*domain.CountLine),
		Sheets:   make(map[string]*domain.CountSheet),
		BinSheet: make(map[string]string),
		Audits:   make(map[string]*domain.CountAudit),
	}
}

func (o *CountingOffice) Handle(c KeyedCommand, stock CountStock) Result {
	switch c.Op {
	case "advance":
		if c.Day <= o.Today || c.Day > 365000 {
			return outcome("stale")
		}
		o.Today = c.Day
		return Result{}
	case "policy", "register":
		return outcome(o.plan(c.Command))
	case "open":
		return outcome(o.open(c.Command, stock))
	case "zone", "observe", "check", "resolve":
		return outcome(o.observe(c))
	case "submit", "approve", "investigate", "abandon", "post":
		return outcome(o.review(c.Command, stock))
	case "seal":
		return outcome(o.seal(c.ID, c.Site))
	default:
		return o.report(c.Command)
	}
}

func (o *CountingOffice) plan(c Command) domain.Fault {
	if c.Op == "policy" {
		if o.Policies[c.ID] != nil {
			return duplicate
		}
		p := &domain.CountPolicy{SKU: c.SKU, Pieces: c.Units, UnitValue: c.Amount, Interval: c.Day, BasisPoints: c.Tax}
		if !p.Valid() {
			return domain.Invalid
		}
		o.Policies[c.ID] = p
		return ""
	}
	if o.Lines[c.ID] != nil {
		return duplicate
	}
	p := o.Policies[c.Ref]
	if p == nil {
		return missing
	}
	for _, line := range o.Lines {
		if line.Site == c.Site && line.SKU == p.SKU {
			return duplicate
		}
	}
	o.Lines[c.ID] = &domain.CountLine{Site: c.Site, SKU: p.SKU, Policy: c.Ref, NextDue: o.Today}
	return ""
}

func (o *CountingOffice) observe(c KeyedCommand) domain.Fault {
	if c.Op == "zone" {
		if _, ok := o.BinSheet[c.ID]; ok {
			return duplicate
		}
		s := o.Sheets[c.Ref]
		if s == nil {
			return missing
		}
		if f := s.AddBin(c.ID, c.Ref, c.Key); f != "" {
			return f
		}
		o.BinSheet[c.ID] = c.Ref
		return ""
	}
	s := o.Sheets[o.BinSheet[c.ID]]
	if s == nil {
		return missing
	}
	state := map[string]string{"observe": "empty", "check": "blind", "resolve": "contested"}[c.Op]
	return s.Record(c.ID, state, c.Actor, c.Units)
}
