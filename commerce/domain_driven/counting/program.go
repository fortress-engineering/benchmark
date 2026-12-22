// Package counting owns the cycle schedule, count sheets and their
// evidence. Only warehouse observations and signed adjustments cross
// the boundary to the physical inventory authority.
package counting

import "network/decision"

type Program struct {
	Policies map[string]Policy
	Lines    map[string]*Line
	Sheets   map[string]*Sheet
	BinSheet map[string]string
	Audits   map[string]Audit
}

func New() Program {
	return Program{
		Policies: map[string]Policy{},
		Lines:    map[string]*Line{},
		Sheets:   map[string]*Sheet{},
		BinSheet: map[string]string{},
		Audits:   map[string]Audit{},
	}
}

type Policy struct {
	SKU                                      string
	Pieces, UnitValue, Interval, BasisPoints int
}

func (p Program) Define(id string, rule Policy) decision.Code {
	if _, ok := p.Policies[id]; ok {
		return decision.Duplicate
	}
	if rule.Pieces < 0 || rule.Pieces > 10000 || rule.UnitValue < 1 || rule.UnitValue > 100000 || rule.Interval < 1 || rule.Interval > 365 || rule.BasisPoints < 0 || rule.BasisPoints > 10000 {
		return decision.Invalid
	}
	p.Policies[id] = rule
	return decision.OK
}

type Line struct {
	Site, PolicyID, Open string
	Policy               Policy
	NextDue              int
	Accuracy
}

func (p Program) Register(id, policy, site string, today int) decision.Code {
	if p.Lines[id] != nil {
		return decision.Duplicate
	}
	rule, ok := p.Policies[policy]
	if !ok {
		return decision.Missing
	}
	for _, l := range p.Lines {
		if l.Site == site && l.Policy.SKU == rule.SKU {
			return decision.Duplicate
		}
	}
	p.Lines[id] = &Line{Site: site, PolicyID: policy, Policy: rule, NextDue: today}
	return decision.OK
}

type DueLine struct {
	SKU                 string
	Day, Late, Priority int
}

func (p Program) Due(site string, today int) map[string]DueLine {
	lines := map[string]DueLine{}
	for id, l := range p.Lines {
		if l.Site == site && l.NextDue <= today && l.Open == "" {
			late := today - l.NextDue
			lines[id] = DueLine{l.Policy.SKU, l.NextDue, late, (late + 1) * l.Policy.UnitValue}
		}
	}
	return lines
}
