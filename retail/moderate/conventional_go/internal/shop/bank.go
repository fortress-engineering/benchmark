package shop

import "orders/internal/trade"

func (s *Store) bank(op string, w trade.Input) string {
	switch op {
	case "deposit":
		if s.Day < s.ClosedThrough {
			return "closed"
		}
		if _, ok := s.Terms[w.Customer]; !ok {
			return "missing"
		}
		if w.Key == "" {
			return "invalid"
		}
		if _, ok := s.Receipts[w.Key]; ok {
			return "duplicate"
		}
		if w.Amount < 1 || w.Amount > 10_000_000 {
			return "invalid"
		}
		rate := s.exchange(w.Customer)
		if rate == 0 {
			return "missing"
		}
		if s.Receipts == nil {
			s.Receipts = map[string]trade.Receipt{}
		}
		s.Receipts[w.Key] = trade.Receipt{Customer: w.Customer, Amount: w.Amount, Free: w.Amount, Rate: rate}
		cash := convert(w.Amount, rate)
		s.post(w.Key, op, trade.Entry{Bank: cash, Holding: -cash})
	case "statement":
		if w.Key == "" {
			return "invalid"
		}
		if _, ok := s.Statements[w.Key]; ok {
			return "duplicate"
		}
		r, ok := s.Receipts[w.Ref]
		if !ok {
			return "missing"
		}
		for _, id := range s.Statements {
			if id == w.Ref {
				return "conflict"
			}
		}
		if w.Amount != convert(r.Amount, r.Rate) {
			return "mismatch"
		}
		if s.Statements == nil {
			s.Statements = map[string]string{}
		}
		s.Statements[w.Key] = w.Ref
	case "closebooks":
		if w.Day <= s.ClosedThrough || w.Day > s.Day+1 {
			return "invalid"
		}
		if len(s.Receipts) != len(s.Statements) {
			return "unmatched"
		}
		for _, inv := range s.Invoices {
			if inv.Disputed {
				return "conflict"
			}
		}
		s.ClosedThrough = w.Day
	}
	return "ok"
}
