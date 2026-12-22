// Package mandates tracks site authority by delegation lineage.
package mandates

import "maps"

type Grant struct {
	Site, Holder, Job, Parent string
	Until                     int
	Revoked                   bool
}

type Register struct{ grants map[string]Grant }

func Open() *Register                          { return &Register{grants: make(map[string]Grant)} }
func (r *Register) Snapshot() map[string]Grant { return maps.Clone(r.grants) }

func (r *Register) active(g Grant, today int) bool {
	for {
		if g.Revoked || today > g.Until {
			return false
		}
		if g.Parent == "" {
			return true
		}
		g = r.grants[g.Parent]
	}
}

func (r *Register) Allows(actor, site, job string, today int) bool {
	for _, g := range r.grants {
		if g.Holder == actor && g.Site == site && g.Job == job && r.active(g, today) {
			return true
		}
	}
	return false
}

func (r *Register) Grant(key, site, issuer, holder, job string, until, today int) string {
	if key == "" || holder == "" || until < today || until > 365000 {
		return "invalid"
	}
	switch job {
	case "planner", "buyer", "auditor", "foreman", "cashier", "broker":
	default:
		return "invalid"
	}
	if _, taken := r.grants[key]; taken {
		return "duplicate"
	}
	if issuer == holder {
		return "forbidden"
	}
	r.grants[key] = Grant{Site: site, Holder: holder, Job: job, Until: until}
	return "ok"
}

func (r *Register) Delegate(key, parent, actor, holder string, until, today int) string {
	g, exists := r.grants[parent]
	if !exists {
		return "missing"
	}
	if actor != g.Holder || !r.active(g, today) {
		return "forbidden"
	}
	if key == "" || holder == "" {
		return "invalid"
	}
	if _, taken := r.grants[key]; taken {
		return "duplicate"
	}
	if until < today || until > g.Until {
		return "invalid"
	}
	for k := parent; k != ""; k = r.grants[k].Parent {
		if r.grants[k].Holder == holder {
			return "conflict"
		}
	}
	g.Holder, g.Parent, g.Until = holder, parent, until
	r.grants[key] = g
	return "ok"
}

func (r *Register) Rescind(key, actor string, admin bool) string {
	g, ok := r.grants[key]
	if !ok {
		return "missing"
	}
	if g.Revoked {
		return "conflict"
	}
	if actor == "" || (!admin && r.grants[g.Parent].Holder != actor) {
		return "forbidden"
	}
	g.Revoked = true
	r.grants[key] = g
	return "ok"
}
