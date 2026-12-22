package shop

import (
	"orders/internal/trade"
	"sort"
)

func (s *Store) trace(w trade.Input) string {
	if _, ok := s.Bins[w.Ref]; !ok {
		return "missing"
	}
	if w.Key == "" {
		return "invalid"
	}
	if _, ok := s.Traces[w.Key]; ok {
		return "duplicate"
	}
	children := map[string][]string{}
	for _, move := range s.Moves {
		if move.Status == "arrived" {
			children[move.Bin] = append(children[move.Bin], move.Child)
		}
	}
	for _, j := range s.Jobs {
		if j.Status == "finished" {
			for _, l := range j.Lines {
				children[l.Bin] = append(children[l.Bin], j.Output)
			}
		}
	}
	keys := []string{w.Ref}
	seen := map[string]bool{w.Ref: true}
	for i := 0; i < len(keys); i++ {
		k := keys[i]
		b := s.Bins[k]
		b.Blocked = true
		s.Bins[k] = b
		for _, child := range children[k] {
			if !seen[child] {
				seen[child] = true
				keys = append(keys, child)
			}
		}
	}
	sort.Strings(keys)
	if s.Traces == nil {
		s.Traces = map[string]trade.Trace{}
	}
	s.Traces[w.Key] = trade.Trace{Bins: keys, Origin: w.Ref, Picks: s.affectedPicks(seen)}
	return "ok"
}
