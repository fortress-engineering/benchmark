package shop

import "orders/internal/trade"

func (s *Store) picking(op string, w trade.Input) string {
	p, exists := s.Picks[w.Key]
	if op == "pick" {
		if w.Key == "" {
			return "invalid"
		}
		if exists {
			return "duplicate"
		}
		ticket, ok := s.Warranties[w.Ref]
		if !ok {
			return "missing"
		}
		order := s.Orders[ticket.Order]
		if ticket.Status != "approved" || order.Status != "shipped" {
			return "conflict"
		}
		for _, pick := range s.Picks {
			if pick.Warranty == w.Ref && pick.Status != "released" {
				return "conflict"
			}
		}
		d, ok := s.Depots[w.From]
		if !ok {
			return "missing"
		}
		if d.Paused {
			return "conflict"
		}
		lines := s.selectBins(w.From, order.SKU, ticket.Units)
		if lines == nil {
			return "capacity"
		}
		p = trade.Pick{Site: w.From, Warranty: w.Ref, Lines: lines, Status: "held"}
		s.holdLines(lines, 1, 0)
		if s.Picks == nil {
			s.Picks = map[string]trade.Pick{}
		}
	} else {
		if !exists {
			return "missing"
		}
		if p.Status != "held" {
			return "conflict"
		}
		if op == "releasepick" {
			s.holdLines(p.Lines, -1, 0)
			p.Status = "released"
		} else {
			ticket := s.Warranties[p.Warranty]
			if ticket.Status != "replaced" || s.Orders[ticket.Order].Status != "shipped" {
				return "conflict"
			}
			value, ok := s.lineValue(p.Lines)
			if !ok {
				return "blocked"
			}
			s.holdLines(p.Lines, -1, -1)
			p.Status, p.Value, p.SentDay = "sent", value, s.Day
		}
	}
	s.Picks[w.Key] = p
	return "ok"
}
