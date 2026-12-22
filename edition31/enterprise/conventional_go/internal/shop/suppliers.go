package shop

import "orders/internal/trade"

func (s *Store) committed(vendor string) int {
	used := 0
	for _, c := range s.Contracts {
		if c.Vendor == vendor && (c.Status == "approved" || c.Status == "ordered") {
			used += c.Price * c.Units
		}
	}
	return used
}
func (s *Store) supplier(op string, w trade.Input) string {
	if w.Role != "admin" || w.Actor == "" {
		return "forbidden"
	}
	v, exists := s.Vendors[w.Key]
	if op == "vendor" {
		if w.Key == "" || w.Limit < 1 || w.Limit > 1_000_000_000 || w.Day < 1 || w.Day > 365 {
			return "invalid"
		}
		if s.committed(w.Key) > w.Limit {
			return "capacity"
		}
		v.Limit, v.Lead = w.Limit, w.Day
	} else {
		if !exists {
			return "missing"
		}
		if v.Frozen == w.Active {
			return "conflict"
		}
		v.Frozen = w.Active
	}
	if s.Vendors == nil {
		s.Vendors = map[string]trade.Vendor{}
	}
	s.Vendors[w.Key] = v
	return "ok"
}
func (s *Store) source(w trade.Input) string {
	f, ok := s.Forecasts[w.Ref]
	if !ok {
		return "missing"
	}
	if !s.allowed(w.Actor, s.Policies[w.Ref].Site, "planner") {
		return "forbidden"
	}
	vendor, ok := s.Vendors[w.From]
	if !ok {
		return "missing"
	}
	if vendor.Frozen {
		return "conflict"
	}
	if w.Key == "" {
		return "invalid"
	}
	if _, ok := s.Contracts[w.Key]; ok {
		return "duplicate"
	}
	if w.Version != f.Version {
		return "stale"
	}
	left := f.Need
	for _, c := range s.Contracts {
		if c.Policy == w.Ref && c.Version == w.Version && c.Status != "cancelled" {
			left -= c.Units
		}
	}
	if left <= 0 {
		return "capacity"
	}
	if w.Amount < 1 || w.Amount > 1_000_000 {
		return "invalid"
	}
	if s.Contracts == nil {
		s.Contracts = map[string]trade.Contract{}
	}
	s.Contracts[w.Key] = trade.Contract{Policy: w.Ref, Version: f.Version, Vendor: w.From, Units: left, Price: w.Amount, Buyer: w.Actor, Due: s.Day + vendor.Lead, Status: "draft"}
	return "ok"
}
