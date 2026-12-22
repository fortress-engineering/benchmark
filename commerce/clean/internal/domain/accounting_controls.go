package domain

const maxCents = 1_000_000_000_000

type Mandate struct {
	Actor, Role string
	Through     int
	Revoked     bool
}

type Mandates map[string]*Mandate

func (m Mandates) Grant(id, actor, role string, through, period int) Fault {
	if m[id] != nil {
		return "duplicate"
	}
	if (role != "prepare" && role != "approve" && role != "audit") || through < period {
		return Invalid
	}
	m[id] = &Mandate{Actor: actor, Role: role, Through: through}
	return ""
}

func (m Mandates) Revoke(id string) Fault {
	grant := m[id]
	if grant == nil {
		return "missing"
	}
	if grant.Revoked {
		return Conflict
	}
	grant.Revoked = true
	return ""
}

func (m Mandates) Allows(actor, role string, period int) bool {
	for _, g := range m {
		if g.Actor == actor && g.Role == role && !g.Revoked && g.Through >= period {
			return true
		}
	}
	return false
}

type Center struct {
	Manager      string
	Limit, Spent int
}

func (c *Center) Budget(actor string, amount int) Fault {
	if c.Manager != actor {
		return Forbidden
	}
	if amount < 1 || amount > maxCents {
		return Invalid
	}
	if amount < c.Spent {
		return "exposure"
	}
	c.Limit = amount
	return ""
}
