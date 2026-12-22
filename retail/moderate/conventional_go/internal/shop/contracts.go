package shop

import "orders/internal/trade"

func (s *Store) contract(op string, w trade.Input) string {
	c, ok := s.Contracts[w.Key]
	if !ok {
		return "missing"
	}
	policy := s.Policies[c.Policy]
	v := s.Vendors[c.Vendor]
	job := map[string]string{"award": "buyer", "tender": "buyer", "abandon": "planner", "unload": "auditor", "reconcile": "cashier"}
	if !s.allowed(w.Actor, policy.Site, job[op]) {
		return "forbidden"
	}
	switch op {
	case "award":
		if c.Status != "draft" {
			return "conflict"
		}
		if w.Actor == c.Buyer {
			return "forbidden"
		}
		if v.Frozen {
			return "conflict"
		}
		if s.Forecasts[c.Policy].Version != c.Version {
			return "stale"
		}
		if s.committed(c.Vendor)+c.Price*c.Units > v.Limit {
			return "capacity"
		}
		c.Officer, c.Status = w.Actor, "approved"
	case "abandon":
		if c.Status != "draft" && c.Status != "approved" {
			return "conflict"
		}
		if c.Buyer != w.Actor {
			return "forbidden"
		}
		c.Status = "cancelled"
	case "tender":
		if c.Status != "approved" {
			return "conflict"
		}
		if w.Actor != c.Officer {
			return "forbidden"
		}
		if v.Frozen {
			return "conflict"
		}
		if w.Ref == "" {
			return "invalid"
		}
		for _, old := range s.Contracts {
			if old.External == w.Ref {
				return "duplicate"
			}
		}
		c.External, c.Status = w.Ref, "ordered"
	case "unload":
		if c.Status != "ordered" {
			return "conflict"
		}
		if w.Actor == c.Buyer || w.Actor == c.Officer {
			return "forbidden"
		}
		if w.Ref == "" {
			return "invalid"
		}
		if _, ok := s.Bins[w.Ref]; ok {
			return "duplicate"
		}
		if w.Day <= s.Day || w.Day > 365000 {
			return "invalid"
		}
		if s.Depots[policy.Site].Paused {
			return "conflict"
		}
		if s.room(policy.Site) < c.Units {
			return "capacity"
		}
		s.putBin(w.Ref, trade.Bin{Site: policy.Site, SKU: policy.SKU, Batch: c.External, Cost: c.Price, Expires: w.Day, OnHand: c.Units})
		c.Bin, c.Status, c.Late = w.Ref, "received", s.Day > c.Due
	case "reconcile":
		if c.Status != "received" {
			return "conflict"
		}
		if w.Amount != c.Price*c.Units {
			return "mismatch"
		}
		if w.From == "" {
			return "invalid"
		}
		for _, other := range s.Contracts {
			if other.Vendor == c.Vendor && other.Remittance == w.From {
				return "duplicate"
			}
		}
		c.Status, c.Remittance = "settled", w.From
	}
	s.Contracts[w.Key] = c
	return "ok"
}
