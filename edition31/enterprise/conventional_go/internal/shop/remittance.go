package shop

import "orders/internal/trade"

func (s *Store) batch(op string, w trade.Input) string {
	b, exists := s.Batches[w.Key]
	if op == "batch" {
		if !s.allowed(w.Actor, w.From, "cashier") {
			return "forbidden"
		}
		if w.Key == "" {
			return "invalid"
		}
		if exists {
			return "duplicate"
		}
		b = trade.Batch{Site: w.From, Clerk: w.Actor, Status: "open", Refs: []string{}}
		if s.Batches == nil {
			s.Batches = map[string]trade.Batch{}
		}
	} else {
		if !exists {
			return "missing"
		}
		role := "cashier"
		if op == "certify" {
			role = "auditor"
		}
		if !s.allowed(w.Actor, b.Site, role) {
			return "forbidden"
		}
		if b.Status != "open" {
			return "conflict"
		}
		if op == "certify" {
			if w.Actor == b.Clerk {
				return "forbidden"
			}
			if len(b.Refs) == 0 {
				return "incomplete"
			}
			if b.Value != w.Amount {
				return "mismatch"
			}
			b.Auditor, b.Status = w.Actor, "sealed"
		} else {
			if b.Clerk != w.Actor {
				return "forbidden"
			}
			id, found := s.Statements[w.Ref]
			if !found {
				return "missing"
			}
			r := s.Receipts[id]
			amount := convert(r.Amount, r.Rate)
			if op == "attach" {
				for _, other := range s.Batches {
					for _, key := range other.Refs {
						if key == w.Ref {
							return "duplicate"
						}
					}
				}
				b.Refs = append(b.Refs, w.Ref)
				b.Value += amount
			} else {
				position := -1
				for i, key := range b.Refs {
					if key == w.Ref {
						position = i
						break
					}
				}
				if position < 0 {
					return "missing"
				}
				b.Refs = append(b.Refs[:position], b.Refs[position+1:]...)
				b.Value -= amount
			}
		}
	}
	s.Batches[w.Key] = b
	return "ok"
}
