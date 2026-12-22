package domain

type Chart map[string]*Account

type Account struct {
	Kind, Parent   string
	Depth, Created int
	Group, Frozen  bool
	Activity       []Trial
}

func (chart Chart) Lookup(id string, group bool) (*Account, Fault) {
	a := chart[id]
	if a == nil {
		return nil, "missing"
	}
	if a.Group != group {
		return nil, "mismatch"
	}
	return a, ""
}

func (chart Chart) AddGroup(id, kind, parent string, period int) Fault {
	if chart[id] != nil {
		return "duplicate"
	}
	switch kind {
	case "asset", "expense", "equity", "debt", "income":
	default:
		return Invalid
	}
	depth := 1
	if parent != "" {
		p, f := chart.Lookup(parent, true)
		if f != "" {
			return f
		}
		if p.Kind != kind {
			return "mismatch"
		}
		depth += p.Depth
		if depth > 6 {
			return "limit"
		}
	}
	chart[id] = &Account{Group: true, Kind: kind, Parent: parent, Depth: depth, Created: period}
	return ""
}

func (chart Chart) AddAccount(id, parent string, period int) Fault {
	if chart[id] != nil {
		return "duplicate"
	}
	p, f := chart.Lookup(parent, true)
	if f != "" {
		return f
	}
	chart[id] = &Account{Parent: parent, Kind: p.Kind, Created: period}
	return ""
}

func (chart Chart) SetFrozen(id string, frozen bool) Fault {
	a, f := chart.Lookup(id, false)
	if f != "" {
		return f
	}
	if a.Frozen == frozen {
		return Conflict
	}
	a.Frozen = frozen
	return ""
}
