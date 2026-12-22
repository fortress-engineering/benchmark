// Package accounting owns the chart of accounts and financial controls.
package accounting

import "network/decision"

type Account struct {
	Kind, Parent  string
	Opened, Level int // zero level designates a posting account
	Frozen        bool
}

type Chart map[string]*Account

func (c Chart) Group(id, kind, parent string, period int) decision.Code {
	if c[id] != nil {
		return decision.Duplicate
	}
	switch kind {
	case "asset", "expense", "equity", "income", "debt":
	default:
		return decision.Invalid
	}
	level := 1
	if parent != "" {
		p := c[parent]
		if p == nil {
			return decision.Missing
		}
		if p.Level == 0 || p.Kind != kind {
			return "mismatch"
		}
		level += p.Level
		if level > 6 {
			return "limit"
		}
	}
	c[id] = &Account{Kind: kind, Parent: parent, Opened: period, Level: level}
	return decision.OK
}

func (c Chart) Account(id, parent string, period int) decision.Code {
	if c[id] != nil {
		return decision.Duplicate
	}
	p := c[parent]
	if p == nil {
		return decision.Missing
	}
	if p.Level == 0 {
		return "mismatch"
	}
	c[id] = &Account{Kind: p.Kind, Parent: parent, Opened: period}
	return decision.OK
}

func (a *Account) Posting() decision.Code {
	if a == nil {
		return decision.Missing
	}
	if a.Level != 0 {
		return "mismatch"
	}
	return decision.OK
}

func (a *Account) Freeze(frozen bool) decision.Code {
	if d := a.Posting(); d != decision.OK {
		return d
	}
	if a.Frozen == frozen {
		return decision.Conflict
	}
	a.Frozen = frozen
	return decision.OK
}
