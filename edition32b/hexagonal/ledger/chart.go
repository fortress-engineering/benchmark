package ledger

import "network/application"

type Account struct {
	Kind, Parent   string
	Created, Level int
	Group, Frozen  bool
	Current        Trial
	History        []ClosedTrial
}

func (b *Books) Group(id, parent, kind string) application.Status {
	if b.Accounts[id] != nil {
		return application.Duplicate
	}
	switch kind {
	case "asset", "expense", "equity", "debt", "income":
	default:
		return application.Invalid
	}
	level := 1
	if parent != "" {
		p := b.Accounts[parent]
		if p == nil {
			return application.Missing
		}
		if !p.Group || p.Kind != kind {
			return "mismatch"
		}
		level = p.Level + 1
		if level > 6 {
			return "limit"
		}
	}
	b.Accounts[id] = &Account{Kind: kind, Parent: parent, Created: b.Period, Group: true, Level: level}
	return application.OK
}

func (b *Books) Account(id, parent string) application.Status {
	if b.Accounts[id] != nil {
		return application.Duplicate
	}
	p := b.Accounts[parent]
	if p == nil {
		return application.Missing
	}
	if !p.Group {
		return "mismatch"
	}
	b.Accounts[id] = &Account{Kind: p.Kind, Parent: parent, Created: b.Period}
	return application.OK
}

func (b *Books) posting(id string) application.Status {
	a := b.Accounts[id]
	if a == nil {
		return application.Missing
	}
	if a.Group {
		return "mismatch"
	}
	return application.OK
}

func (b *Books) SetFrozen(id string, frozen bool) application.Status {
	if s := b.posting(id); s != application.OK {
		return s
	}
	a := b.Accounts[id]
	if a.Frozen == frozen {
		return application.Conflict
	}
	a.Frozen = frozen
	return application.OK
}
