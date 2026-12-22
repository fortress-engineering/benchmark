package entity

import "orders/internal/trade"

type Authority struct{ grants map[string]trade.Grant }

func (a *Authority) Grant(key, site, job, holder, admin string, until, today int) string {
	if key == "" || holder == "" || until < today || until > 365000 {
		return "invalid"
	}
	switch job {
	case "planner", "buyer", "auditor", "foreman", "cashier", "broker":
	default:
		return "invalid"
	}
	if _, used := a.grants[key]; used {
		return "duplicate"
	}
	if holder == admin {
		return "forbidden"
	}
	record(&a.grants, key, trade.Grant{Site: site, Job: job, Holder: holder, Until: until})
	return "ok"
}

// Check ancestry at use time. Revoking a parent invalidates descendants
// without rewriting history or disabling a holder's independent grants.
func (a Authority) active(key string, today int) bool {
	for key != "" {
		g, ok := a.grants[key]
		if !ok || g.Revoked || today > g.Until {
			return false
		}
		key = g.Parent
	}
	return true
}

func (a Authority) Allows(actor, site, job string, today int) bool {
	for key, g := range a.grants {
		if g.Holder == actor && g.Site == site && g.Job == job && a.active(key, today) {
			return true
		}
	}
	return false
}

func (a Authority) Delegate(key, parent, actor, holder string, until, today int) string {
	g, found := a.grants[parent]
	if !found {
		return "missing"
	}
	if actor != g.Holder || !a.active(parent, today) {
		return "forbidden"
	}
	if holder == "" {
		return "invalid"
	}
	if code := unused(a.grants, key); code != "ok" {
		return code
	}
	if until < today || until > g.Until {
		return "invalid"
	}
	for id := parent; id != ""; id = a.grants[id].Parent {
		if a.grants[id].Holder == holder {
			return "conflict"
		}
	}
	g.Parent, g.Holder, g.Until = parent, holder, until
	a.grants[key] = g
	return "ok"
}

func (a Authority) Rescind(key, actor string, admin bool) string {
	g, ok := a.grants[key]
	if !ok {
		return "missing"
	}
	if g.Revoked {
		return "conflict"
	}
	if actor == "" || (!admin && actor != a.grants[g.Parent].Holder) {
		return "forbidden"
	}
	g.Revoked = true
	a.grants[key] = g
	return "ok"
}
