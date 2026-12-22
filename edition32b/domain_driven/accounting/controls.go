package accounting

import "network/decision"

type Mandate struct {
	Actor, Role string
	Through     int
	Revoked     bool
}

type Mandates map[string]*Mandate

func (m Mandates) Grant(id, actor, role string, through, period int) decision.Code {
	if m[id] != nil {
		return decision.Duplicate
	}
	if (role != "prepare" && role != "approve" && role != "audit") || through < period {
		return decision.Invalid
	}
	m[id] = &Mandate{Actor: actor, Role: role, Through: through}
	return decision.OK
}

func (m *Mandate) Revoke() decision.Code {
	if m == nil {
		return decision.Missing
	}
	if m.Revoked {
		return decision.Conflict
	}
	m.Revoked = true
	return decision.OK
}

func (m Mandates) Allows(actor, role string, period int) bool {
	for _, g := range m {
		if !g.Revoked && g.Actor == actor && g.Role == role && g.Through >= period {
			return true
		}
	}
	return false
}

type Budget struct{ Limit, Spent int }
type Center struct {
	Manager string
	Budgets map[int]Budget
}

type Centers map[string]*Center

func (c Centers) Open(id, manager string) decision.Code {
	if c[id] != nil {
		return decision.Duplicate
	}
	c[id] = &Center{Manager: manager, Budgets: map[int]Budget{}}
	return decision.OK
}

const MaxAmount = 1_000_000_000_000

func (c *Center) SetBudget(day, period, amount int, actor string) decision.Code {
	if c == nil {
		return decision.Missing
	}
	if day != period {
		return "stale"
	}
	if actor != c.Manager {
		return decision.Forbidden
	}
	if amount < 1 || amount > MaxAmount {
		return decision.Invalid
	}
	b := c.Budgets[period]
	if amount < b.Spent {
		return "exposure"
	}
	b.Limit = amount
	c.Budgets[period] = b
	return decision.OK
}

func (c *Center) Book(period, expense int) decision.Code {
	b := c.Budgets[period]
	if b.Spent+expense > b.Limit {
		return "budget"
	}
	b.Spent += expense
	c.Budgets[period] = b
	return decision.OK
}
