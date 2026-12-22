package shop

import (
	"orders/internal/trade"
	"sort"
)

// Selection has no side effects. Reserve the whole request only after all its
// lines have been checked.
func (s *Store) selectBins(site, sku string, n int) []trade.Line {
	var keys []string
	for k, b := range s.Bins {
		if b.Site == site && b.SKU == sku && s.usable(b) && b.OnHand > b.Held {
			keys = append(keys, k)
		}
	}
	sort.Slice(keys, func(i, j int) bool {
		a, b := s.Bins[keys[i]].Expires, s.Bins[keys[j]].Expires
		return a < b || a == b && keys[i] < keys[j]
	})
	var lines []trade.Line
	for _, k := range keys {
		b := s.Bins[k]
		size := min(n, b.OnHand-b.Held)
		lines = append(lines, trade.Line{Bin: k, Cost: b.Cost, Units: size})
		n -= size
		if n == 0 {
			return lines
		}
	}
	return nil
}
func (s *Store) holdLines(lines []trade.Line, held, physical int) {
	for _, l := range lines {
		b := s.Bins[l.Bin]
		b.Held += l.Units * held
		b.OnHand += l.Units * physical
		s.Bins[l.Bin] = b
	}
}
func (s *Store) lineValue(lines []trade.Line) (int, bool) {
	total := 0
	for _, l := range lines {
		if !s.usable(s.Bins[l.Bin]) {
			return 0, false
		}
		total += l.Units * l.Cost
	}
	return total, true
}
