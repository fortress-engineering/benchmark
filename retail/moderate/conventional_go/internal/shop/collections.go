package shop

import "orders/internal/trade"

func (s *Store) collect(op string, w trade.Input) string {
	if op == "forgive" && s.Day < s.ClosedThrough {
		return "closed"
	}
	inv, ok := s.Invoices[w.Key]
	if !ok {
		return "missing"
	}
	if inv.Open == 0 {
		return "conflict"
	}
	if op == "dispute" {
		if inv.Disputed == w.Active {
			return "conflict"
		}
		inv.Disputed = w.Active
	} else {
		if inv.Disputed {
			return "conflict"
		}
		if op == "chase" {
			if s.Day <= inv.Due {
				return "early"
			}
			if inv.Last == s.Day {
				return "duplicate"
			}
			inv.Notices++
			inv.Last = s.Day
		} else {
			if inv.Notices < 2 {
				return "conflict"
			}
			if w.Role != "manager" || w.Actor == "" {
				return "forbidden"
			}
			loss := convert(inv.Open, s.Offers[w.Key].Rate)
			s.post(w.Key, op, trade.Entry{Debtors: -loss, Loss: loss})
			inv.Open = 0
			inv.Written = true
		}
	}
	s.Invoices[w.Key] = inv
	return "ok"
}
