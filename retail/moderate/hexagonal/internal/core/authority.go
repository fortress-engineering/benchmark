package core

import "orders/internal/trade"

type Authority interface {
	SaveGrant(string, trade.Grant)
}

// Parents always predate their children. A revoked ancestor disables the
// entire chain without editing descendants or past decisions.
func activeGrant(d State, g trade.Grant) bool {
	for {
		if g.Revoked || d.Day > g.Until {
			return false
		}
		if g.Parent == "" {
			return true
		}
		g = d.Grants[g.Parent]
	}
}

func authorized(d State, actor, site, job string) bool {
	for _, g := range d.Grants {
		if g.Holder == actor && g.Site == site && g.Job == job && activeGrant(d, g) {
			return true
		}
	}
	return false
}

func permissions(out Authority, op string, w trade.Input, d State) string {
	switch op {
	case "grant":
		if w.Role != "admin" || w.Actor == "" {
			return "forbidden"
		}
		if _, exists := d.Depots[w.From]; !exists {
			return "missing"
		}
		if w.Key == "" || w.To == "" || w.Day < d.Day || w.Day > 365000 {
			return "invalid"
		}
		switch w.Ref {
		case "planner", "buyer", "auditor", "foreman", "cashier", "broker":
		default:
			return "invalid"
		}
		if _, used := d.Grants[w.Key]; used {
			return "duplicate"
		}
		if w.To == w.Actor {
			return "forbidden"
		}
		out.SaveGrant(w.Key, trade.Grant{Site: w.From, Holder: w.To, Job: w.Ref, Until: w.Day})
	case "delegate":
		parent, exists := d.Grants[w.Ref]
		if !exists {
			return "missing"
		}
		if w.Actor != parent.Holder || !activeGrant(d, parent) {
			return "forbidden"
		}
		if w.To == "" {
			return "invalid"
		}
		if code := fresh(d.Grants, w.Key); code != "" {
			return code
		}
		if w.Day < d.Day || w.Day > parent.Until {
			return "invalid"
		}
		for g := parent; ; g = d.Grants[g.Parent] {
			if g.Holder == w.To {
				return "conflict"
			}
			if g.Parent == "" {
				break
			}
		}
		child := parent
		child.Holder, child.Until, child.Parent = w.To, w.Day, w.Ref
		out.SaveGrant(w.Key, child)
	case "rescind":
		g, exists := d.Grants[w.Key]
		if !exists {
			return "missing"
		}
		if g.Revoked {
			return "conflict"
		}
		if w.Actor == "" || (w.Role != "admin" && w.Actor != d.Grants[g.Parent].Holder) {
			return "forbidden"
		}
		g.Revoked = true
		out.SaveGrant(w.Key, g)
	}
	return "ok"
}
