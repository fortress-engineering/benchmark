package shop

import "orders/internal/trade"

func (s *Store) returnParts(op string, w trade.Input) string {
	r, exists := s.RMAs[w.Key]
	if op == "rma" {
		if w.Key == "" {
			return "invalid"
		}
		if exists {
			return "duplicate"
		}
		p, ok := s.Picks[w.Ref]
		if !ok {
			return "missing"
		}
		if p.Status != "sent" {
			return "conflict"
		}
		for _, prior := range s.RMAs {
			if prior.Pick == w.Ref {
				return "duplicate"
			}
		}
		if p.SentDay+30 < s.Day {
			return "expired"
		}
		r = trade.RMA{Pick: w.Ref, Status: "authorized"}
		if s.RMAs == nil {
			s.RMAs = map[string]trade.RMA{}
		}
	} else {
		if !exists {
			return "missing"
		}
		p := s.Picks[r.Pick]
		if op == "receiveback" {
			if r.Status != "authorized" {
				return "conflict"
			}
			if s.room(p.Site) < s.Warranties[p.Warranty].Units {
				return "capacity"
			}
			s.holdLines(p.Lines, 0, 1)
			s.blockLines(p.Lines, true)
			r.Status = "received"
		} else {
			if r.Status != "received" {
				return "conflict"
			}
			for _, l := range p.Lines {
				b := s.Bins[l.Bin]
				if w.Active && b.Expires <= s.Day {
					return "expired"
				}
				if !w.Active && b.OnHand-b.Held < l.Units {
					return "capacity"
				}
			}
			if w.Active {
				s.blockLines(p.Lines, false)
				r.Status = "released"
			} else {
				s.holdLines(p.Lines, 0, -1)
				r.Status = "scrapped"
			}
		}
	}
	s.RMAs[w.Key] = r
	return "ok"
}
func (s *Store) blockLines(lines []trade.Line, blocked bool) {
	for _, l := range lines {
		b := s.Bins[l.Bin]
		b.Blocked = blocked
		s.Bins[l.Bin] = b
	}
}
