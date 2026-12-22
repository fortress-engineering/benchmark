package shop

import "orders/internal/trade"

func (s *Store) transfer(op string, w trade.Input) string {
	m, exists := s.Moves[w.Key]
	if op == "move" {
		if w.Key == "" {
			return "invalid"
		}
		if exists {
			return "duplicate"
		}
		b, ok := s.Bins[w.Ref]
		if !ok {
			return "missing"
		}
		if !s.usable(b) {
			return "blocked"
		}
		d, ok := s.Depots[w.To]
		if !ok {
			return "missing"
		}
		if d.Paused || w.To == b.Site {
			return "conflict"
		}
		if w.Units <= 0 || w.Units > b.OnHand-b.Held || w.Units > s.room(w.To) {
			return "capacity"
		}
		b.OnHand -= w.Units
		s.Bins[w.Ref] = b
		m = trade.Move{Bin: w.Ref, To: w.To, Units: w.Units, Status: "transit"}
		if s.Moves == nil {
			s.Moves = map[string]trade.Move{}
		}
	} else {
		if !exists {
			return "missing"
		}
		if m.Status != "transit" {
			return "conflict"
		}
		b := s.Bins[m.Bin]
		if op == "arrive" {
			if w.Ref == "" {
				return "invalid"
			}
			if _, ok := s.Bins[w.Ref]; ok {
				return "duplicate"
			}
			b.Site, b.Held, b.OnHand = m.To, 0, m.Units
			s.putBin(w.Ref, b)
			m.Status, m.Child = "arrived", w.Ref
		} else {
			if s.room(b.Site) < m.Units {
				return "capacity"
			}
			b.OnHand += m.Units
			s.Bins[m.Bin] = b
			m.Status = "reversed"
		}
	}
	s.Moves[w.Key] = m
	return "ok"
}
