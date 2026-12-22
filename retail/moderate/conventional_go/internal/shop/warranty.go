package shop

import "orders/internal/trade"

// The entitlement is measured against one shipment, even after replacement.
func (s *Store) warranty(op string, w trade.Input) string {
	t, exists := s.Warranties[w.Key]
	if op == "warrant" {
		order, found := s.Orders[w.ID]
		if !found {
			return "missing"
		}
		if order.Status != "shipped" {
			return "conflict"
		}
		if w.Key == "" || w.Actor == "" {
			return "invalid"
		}
		if exists {
			return "duplicate"
		}
		if w.Day <= s.Day || w.Day > 365000 {
			return "invalid"
		}
		left := order.Units
		for _, prior := range s.Warranties {
			if prior.Order == w.ID && prior.Status != "void" {
				left -= prior.Units
			}
		}
		if w.Units < 1 || w.Units > left {
			return "capacity"
		}
		t = trade.Warranty{Order: w.ID, Clerk: w.Actor, Units: w.Units, Until: w.Day, Status: "open"}
		if s.Warranties == nil {
			s.Warranties = make(map[string]trade.Warranty)
		}
	} else {
		if !exists {
			return "missing"
		}
		switch op {
		case "validate":
			if t.Status != "open" || s.Orders[t.Order].Status != "shipped" {
				return "conflict"
			}
			if t.Until < s.Day {
				return "expired"
			}
			if w.Actor == "" || w.Actor == t.Clerk {
				return "forbidden"
			}
			t.Agent, t.Status = w.Actor, "approved"
		case "replace":
			if t.Status != "approved" || s.Orders[t.Order].Status != "shipped" {
				return "conflict"
			}
			if t.Units != w.Units {
				return "mismatch"
			}
			t.Status = "replaced"
		case "withdraw":
			if t.Status != "open" && t.Status != "approved" {
				return "conflict"
			}
			t.Status = "void"
		}
	}
	s.Warranties[w.Key] = t
	return "ok"
}
