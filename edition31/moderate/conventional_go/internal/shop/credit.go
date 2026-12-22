package shop

import "orders/internal/trade"

func (s *Store) outstanding(customer string) int {
	total := 0
	for _, bill := range s.Invoices {
		if bill.Customer == customer {
			total += bill.Open
		}
	}
	return total
}
func (s *Store) terms(op string, w trade.Input) string {
	t, ok := s.Terms[w.Customer]
	switch op {
	case "rate":
		if (w.Currency != "EUR" && w.Currency != "GBP") || w.Rate < 1 || w.Rate > 1000 {
			return "invalid"
		}
		if s.Rates == nil {
			s.Rates = make(map[string]int)
		}
		s.Rates[w.Currency] = w.Rate
		return "ok"
	case "suspend":
		if !ok {
			return "missing"
		}
		if t.Frozen == w.Active {
			return "conflict"
		}
		t.Frozen = w.Active
	case "terms":
		if !s.Customers[w.Customer] {
			return "inactive"
		}
		if w.Currency != "USD" && w.Currency != "EUR" && w.Currency != "GBP" {
			return "invalid"
		}
		if w.Limit < 1 || w.Limit > 1_000_000_000 || w.Day < 1 || w.Day > 90 || w.Rate < 0 || w.Rate > 2500 {
			return "invalid"
		}
		if ok && w.Currency != t.Currency {
			return "conflict"
		}
		if s.outstanding(w.Customer) > w.Limit {
			return "capacity"
		}
		t = trade.Terms{Currency: w.Currency, Limit: w.Limit, Days: w.Day, TaxRate: w.Rate, Frozen: t.Frozen}
		if s.Terms == nil {
			s.Terms = map[string]trade.Terms{}
		}
	}
	s.Terms[w.Customer] = t
	return "ok"
}
