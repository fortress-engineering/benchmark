package ledger

import "network/application"

type Mandate struct {
	Actor, Role string
	Through     int
	Revoked     bool
}

func (b *Books) Grant(id, actor, role string, day int) application.Status {
	if b.Mandates[id] != nil {
		return application.Duplicate
	}
	if (role != "prepare" && role != "approve" && role != "audit") || day < b.Period {
		return application.Invalid
	}
	b.Mandates[id] = &Mandate{Actor: actor, Role: role, Through: day}
	return application.OK
}

func (b *Books) Revoke(id string) application.Status {
	m := b.Mandates[id]
	if m == nil {
		return application.Missing
	}
	if m.Revoked {
		return application.Conflict
	}
	m.Revoked = true
	return application.OK
}

func (b *Books) authorized(actor, role string) bool {
	for _, m := range b.Mandates {
		if m.Actor == actor && m.Role == role && !m.Revoked && b.Period <= m.Through {
			return true
		}
	}
	return false
}

type Center struct {
	Manager      string
	Limit, Spent int
}

func (b *Books) Center(id, manager string) application.Status {
	if b.Centers[id] != nil {
		return application.Duplicate
	}
	b.Centers[id] = &Center{Manager: manager}
	return application.OK
}

func (b *Books) Budget(id, actor string, day, amount int) application.Status {
	c := b.Centers[id]
	if c == nil {
		return application.Missing
	}
	if day != b.Period {
		return "stale"
	}
	if actor != c.Manager {
		return application.Forbidden
	}
	if amount <= 0 || amount > maxAmount {
		return application.Invalid
	}
	if amount < c.Spent {
		return "exposure"
	}
	c.Limit = amount
	return application.OK
}
