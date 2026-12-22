package ledger

import "network/wire"

const maxAmount = 1_000_000_000_000

type mandate struct {
	Actor, Kind string
	Through     int
	Revoked     bool
}

func (b *books) mandate(c wire.Command) wire.Result {
	m := b.Mandates[c.ID]
	if c.Op == "revoke" {
		if m == nil {
			return result("missing")
		}
		if m.Revoked {
			return result("conflict")
		}
		m.Revoked = true
		return result("ok")
	}
	if m != nil {
		return result("duplicate")
	}
	switch c.Kind {
	case "prepare", "approve", "audit":
	default:
		return result("invalid")
	}
	if c.Day < b.Period {
		return result("invalid")
	}
	b.Mandates[c.ID] = &mandate{Actor: c.Ref, Kind: c.Kind, Through: c.Day}
	return result("ok")
}

func (b *books) authorized(actor, kind string) bool {
	for _, m := range b.Mandates {
		if m.Actor == actor && m.Kind == kind && !m.Revoked && m.Through >= b.Period {
			return true
		}
	}
	return false
}

type center struct {
	Manager      string
	Limit, Spent int
}

func (b *books) center(c wire.Command) wire.Result {
	unit := b.Centers[c.ID]
	if c.Op == "center" {
		if unit != nil {
			return result("duplicate")
		}
		b.Centers[c.ID] = &center{Manager: c.Actor}
		return result("ok")
	}
	if unit == nil {
		return result("missing")
	}
	if c.Op == "allowance" {
		return row(c.ID, b.Period, unit.Manager, unit.Limit, unit.Spent, unit.Limit-unit.Spent)
	}
	if c.Day != b.Period {
		return result("stale")
	}
	if c.Actor != unit.Manager {
		return result("forbidden")
	}
	if c.Amount < 1 || c.Amount > maxAmount {
		return result("invalid")
	}
	if c.Amount < unit.Spent {
		return result("exposure")
	}
	unit.Limit = c.Amount
	return result("ok")
}
