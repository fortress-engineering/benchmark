package shop

import "orders/internal/trade"

func (s *Store) replenish(op string, w trade.Input) string {
	p, exists := s.Policies[w.Key]
	if op == "policy" {
		d, ok := s.Depots[w.From]
		_, known := s.Products[w.SKU]
		if !ok || !known {
			return "missing"
		}
		if w.Key == "" || w.Units < 0 || w.Units >= w.Limit || w.Limit > d.Limit {
			return "invalid"
		}
		for k, other := range s.Policies {
			if k != w.Key && other.Site == w.From && other.SKU == w.SKU {
				return "duplicate"
			}
		}
		if exists && (p.Site != w.From || p.SKU != w.SKU) {
			return "conflict"
		}
		if s.Policies == nil {
			s.Policies = map[string]trade.Policy{}
		}
		s.Policies[w.Key] = trade.Policy{Site: w.From, SKU: w.SKU, Floor: w.Units, Target: w.Limit}
		return "ok"
	}
	if !exists {
		return "missing"
	}
	if w.Day < 1 || w.Day > 365 {
		return "invalid"
	}
	f := trade.Forecast{Day: s.Day, Version: s.Forecasts[w.Key].Version + 1}
	for _, pick := range s.Picks {
		if pick.Status == "sent" && pick.Site == p.Site && pick.SentDay > s.Day-w.Day {
			for _, l := range pick.Lines {
				if s.Bins[l.Bin].SKU == p.SKU {
					f.Demand += l.Units
				}
			}
		}
	}
	for _, b := range s.Bins {
		if b.Site == p.Site && b.SKU == p.SKU && s.usable(b) {
			f.Available += b.OnHand - b.Held
		}
	}
	for _, m := range s.Moves {
		if m.Status == "transit" && m.To == p.Site && s.Bins[m.Bin].SKU == p.SKU {
			f.Available += m.Units
		}
	}
	if f.Available < p.Floor {
		f.Need = p.Target - f.Available
	}
	if s.Forecasts == nil {
		s.Forecasts = map[string]trade.Forecast{}
	}
	s.Forecasts[w.Key] = f
	return "ok"
}
