package shop

import "orders/internal/trade"

// Site stock and purchasing exposure are local. The receivable control
// account is reported globally, and must never be added across sites.
func (s *Store) audit(w trade.Input) string {
	if !s.allowed(w.Actor, w.From, "auditor") {
		return "forbidden"
	}
	if w.Key == "" {
		return "invalid"
	}
	if _, ok := s.Snapshots[w.Key]; ok {
		return "duplicate"
	}
	r := trade.Snapshot{Site: w.From, Day: s.Day}
	for _, b := range s.Bins {
		if b.Site == w.From {
			r.Stock += b.OnHand * b.Cost
		}
	}
	for _, c := range s.Contracts {
		if s.Policies[c.Policy].Site == w.From && (c.Status == "approved" || c.Status == "ordered") {
			r.Committed += c.Price * c.Units
		}
	}
	for _, j := range s.Jobs {
		if j.Site == w.From && j.Status == "running" {
			for _, l := range j.Lines {
				r.WIP += l.Cost * l.Units
			}
		}
	}
	for _, b := range s.Batches {
		if b.Site == w.From && b.Status == "exported" {
			r.Exported += b.Value
		}
	}
	for _, m := range s.Messages {
		if m.Status != "delivered" && s.Batches[m.Batch].Site == w.From {
			r.Pending++
		}
	}
	for _, e := range s.Journal {
		r.Debt += e.Debtors
	}
	if s.Snapshots == nil {
		s.Snapshots = map[string]trade.Snapshot{}
	}
	s.Snapshots[w.Key] = r
	return "ok"
}
