package shop

import "orders/internal/trade"

// Unwind only the last use of both balances. Moving rounding residuals back
// in another order would leave the converted outstanding totals inconsistent.
func (s *Store) reversible(key string, a trade.Allocation) bool {
	for n := len(s.Journal) - 1; n >= 0; n-- {
		e := s.Journal[n]
		if e.Action != "match" {
			continue
		}
		if e.Key == key {
			return true
		}
		other := s.Allocations[e.Key]
		if !other.Reversed && (other.Invoice == a.Invoice || other.Receipt == a.Receipt) {
			return false
		}
	}
	return false
}
func (s *Store) allocate(op string, w trade.Input) string {
	if s.Day < s.ClosedThrough {
		return "closed"
	}
	a, exists := s.Allocations[w.Key]
	if op == "unmatch" {
		if !exists {
			return "missing"
		}
		inv, r := s.Invoices[a.Invoice], s.Receipts[a.Receipt]
		if a.Reversed || inv.Written {
			return "conflict"
		}
		if !s.reversible(w.Key, a) {
			return "sequence"
		}
		inv.Open += a.Amount
		r.Free += a.Amount
		a.Reversed = true
		s.Invoices[a.Invoice], s.Receipts[a.Receipt] = inv, r
		s.post(w.Key, op, trade.Entry{Debtors: a.Debt, Holding: -a.Cash, FX: a.Cash - a.Debt})
	} else {
		if w.Key == "" {
			return "invalid"
		}
		if exists {
			return "duplicate"
		}
		inv, i := s.Invoices[w.Ref]
		r, j := s.Receipts[w.From]
		if !i || !j {
			return "missing"
		}
		if inv.Customer != r.Customer {
			return "mismatch"
		}
		if inv.Disputed {
			return "conflict"
		}
		if w.Amount < 1 || w.Amount > inv.Open || w.Amount > r.Free {
			return "capacity"
		}
		rate := s.Offers[w.Ref].Rate
		debt := convert(inv.Open, rate) - convert(inv.Open-w.Amount, rate)
		cash := convert(r.Free, r.Rate) - convert(r.Free-w.Amount, r.Rate)
		inv.Open -= w.Amount
		r.Free -= w.Amount
		a = trade.Allocation{Invoice: w.Ref, Receipt: w.From, Amount: w.Amount, Debt: debt, Cash: cash}
		s.Invoices[w.Ref], s.Receipts[w.From] = inv, r
		s.post(w.Key, op, trade.Entry{Debtors: -debt, Holding: cash, FX: debt - cash})
	}
	if s.Allocations == nil {
		s.Allocations = map[string]trade.Allocation{}
	}
	s.Allocations[w.Key] = a
	return "ok"
}
