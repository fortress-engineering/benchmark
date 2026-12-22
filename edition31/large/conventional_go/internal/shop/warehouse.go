package shop

import "orders/internal/trade"

// A shipment in transit no longer takes source space but already takes target space.
func (s *Store) room(site string) int {
	space := s.Depots[site].Limit
	for _, b := range s.Bins {
		if b.Site == site {
			space -= b.OnHand
		}
	}
	for _, m := range s.Moves {
		if m.To == site && m.Status == "transit" {
			space -= m.Units
		}
	}
	return space
}
func (s *Store) usable(b trade.Bin) bool { return !b.Blocked && b.Expires > s.Day }
func (s *Store) putBin(key string, b trade.Bin) {
	if s.Bins == nil {
		s.Bins = map[string]trade.Bin{}
	}
	s.Bins[key] = b
}
func (s *Store) warehouse(op string, w trade.Input) string {
	switch op {
	case "depot":
		if w.Key == "" || w.Limit <= 0 || w.Limit > 1_000_000 {
			return "invalid"
		}
		if _, exists := s.Depots[w.Key]; exists {
			return "duplicate"
		}
		if s.Depots == nil {
			s.Depots = map[string]trade.Depot{}
		}
		s.Depots[w.Key] = trade.Depot{Limit: w.Limit}
	case "pause":
		d, ok := s.Depots[w.Key]
		if !ok {
			return "missing"
		}
		if d.Paused == w.Active {
			return "conflict"
		}
		d.Paused = w.Active
		s.Depots[w.Key] = d
	case "inbound":
		site, ok := s.Depots[w.To]
		if !ok {
			return "missing"
		}
		if site.Paused {
			return "conflict"
		}
		if _, exists := s.Products[w.SKU]; !exists {
			return "missing"
		}
		if w.Key == "" || w.Ref == "" {
			return "invalid"
		}
		if _, exists := s.Bins[w.Key]; exists {
			return "duplicate"
		}
		if w.Amount <= 0 || w.Amount > 1_000_000 || w.Units <= 0 || w.Units > 1_000_000 || w.Day <= s.Day || w.Day > 365000 {
			return "invalid"
		}
		if s.room(w.To) < w.Units {
			return "capacity"
		}
		s.putBin(w.Key, trade.Bin{SKU: w.SKU, Site: w.To, Batch: w.Ref, OnHand: w.Units, Cost: w.Amount, Expires: w.Day})
	default:
		b, ok := s.Bins[w.Key]
		if !ok {
			return "missing"
		}
		if op == "count" {
			if b.Held != 0 {
				return "conflict"
			}
			if w.Units < 0 || w.Units > 1_000_000 {
				return "invalid"
			}
			if w.Actor == "" {
				return "forbidden"
			}
			if w.Units-b.OnHand > s.room(b.Site) {
				return "capacity"
			}
			s.Counts = append(s.Counts, trade.Count{Bin: w.Key, Actor: w.Actor, Before: b.OnHand, After: w.Units, Day: s.Day})
			b.OnHand = w.Units
		} else {
			if b.Blocked == w.Active {
				return "conflict"
			}
			b.Blocked = w.Active
		}
		s.Bins[w.Key] = b
	}
	return "ok"
}
