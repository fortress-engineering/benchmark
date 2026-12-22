package shop

import "orders/internal/trade"

func (s *Store) parts(op string, w trade.Input) string {
	if w.Role != "engineer" || w.Actor == "" {
		return "forbidden"
	}
	_, used := s.Parts[w.Key]
	if op == "removecomponent" {
		if !used {
			return "missing"
		}
		delete(s.Parts, w.Key)
		return "ok"
	}
	_, product := s.Products[w.SKU]
	_, material := s.Products[w.Ref]
	if !product || !material {
		return "missing"
	}
	if w.Units < 1 || w.Units > 100 || w.Key == "" {
		return "invalid"
	}
	if used {
		return "duplicate"
	}
	deps := map[string][]string{}
	for _, p := range s.Parts {
		if p.SKU == w.SKU && p.Material == w.Ref {
			return "duplicate"
		}
		deps[p.SKU] = append(deps[p.SKU], p.Material)
	}
	// Searching from the proposed input also catches indirect self-use.
	seen := map[string]bool{}
	queue := []string{w.Ref}
	for len(queue) > 0 {
		item := queue[0]
		queue = queue[1:]
		if item == w.SKU {
			return "cycle"
		}
		if !seen[item] {
			seen[item] = true
			queue = append(queue, deps[item]...)
		}
	}
	if s.Parts == nil {
		s.Parts = map[string]trade.Part{}
	}
	s.Parts[w.Key] = trade.Part{SKU: w.SKU, Material: w.Ref, Units: w.Units}
	return "ok"
}
