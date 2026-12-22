package shop

import (
	"orders/internal/trade"
	"sort"
)

func (s *Store) affectedPicks(bins map[string]bool) []string {
	keys := []string{}
	for id, p := range s.Picks {
		if p.Status == "sent" {
			for _, l := range p.Lines {
				if bins[l.Bin] {
					keys = append(keys, id)
					break
				}
			}
		}
	}
	sort.Strings(keys)
	return keys
}
func (s *Store) recall(w trade.Input) string {
	if w.Key == "" {
		return "invalid"
	}
	if _, ok := s.Recalls[w.Key]; ok {
		return "duplicate"
	}
	bins := map[string]bool{}
	count := 0
	for k, b := range s.Bins {
		if b.Batch != w.Ref {
			continue
		}
		bins[k] = true
		count += b.OnHand
		b.Blocked = true
		s.Bins[k] = b
	}
	if len(bins) == 0 {
		return "missing"
	}
	if s.Recalls == nil {
		s.Recalls = map[string]trade.Recall{}
	}
	s.Recalls[w.Key] = trade.Recall{Batch: w.Ref, Units: count, Picks: s.affectedPicks(bins)}
	return "ok"
}
