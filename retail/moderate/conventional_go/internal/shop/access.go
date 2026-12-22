package shop

import "orders/internal/trade"

func (s *Store) activeGrant(id string) bool {
	for id != "" {
		g := s.Grants[id]
		if g.Revoked || g.Until < s.Day {
			return false
		}
		id = g.Parent
	}
	return true
}
func (s *Store) allowed(actor, site, job string) bool {
	for id, g := range s.Grants {
		if g.Holder == actor && g.Site == site && g.Job == job && s.activeGrant(id) {
			return true
		}
	}
	return false
}
func (s *Store) access(op string, w trade.Input) string {
	g, exists := s.Grants[w.Key]
	switch op {
	case "grant":
		if w.Role != "admin" || w.Actor == "" {
			return "forbidden"
		}
		if _, ok := s.Depots[w.From]; !ok {
			return "missing"
		}
		if w.Key == "" || w.To == "" || w.Day < s.Day || w.Day > 365000 {
			return "invalid"
		}
		switch w.Ref {
		case "planner", "buyer", "auditor", "foreman", "cashier", "broker":
		default:
			return "invalid"
		}
		if exists {
			return "duplicate"
		}
		if w.Actor == w.To {
			return "forbidden"
		}
		g = trade.Grant{Holder: w.To, Job: w.Ref, Site: w.From, Until: w.Day}
	case "delegate":
		p, ok := s.Grants[w.Ref]
		if !ok {
			return "missing"
		}
		if p.Holder != w.Actor || !s.activeGrant(w.Ref) {
			return "forbidden"
		}
		if w.Key == "" || w.To == "" {
			return "invalid"
		}
		if exists {
			return "duplicate"
		}
		if w.Day < s.Day || w.Day > p.Until {
			return "invalid"
		}
		for k := w.Ref; k != ""; k = s.Grants[k].Parent {
			if s.Grants[k].Holder == w.To {
				return "conflict"
			}
		}
		g = trade.Grant{Holder: w.To, Job: p.Job, Site: p.Site, Parent: w.Ref, Until: w.Day}
	case "rescind":
		if !exists {
			return "missing"
		}
		if g.Revoked {
			return "conflict"
		}
		if w.Actor == "" || w.Role != "admin" && s.Grants[g.Parent].Holder != w.Actor {
			return "forbidden"
		}
		g.Revoked = true
	}
	if s.Grants == nil {
		s.Grants = map[string]trade.Grant{}
	}
	s.Grants[w.Key] = g
	return "ok"
}
