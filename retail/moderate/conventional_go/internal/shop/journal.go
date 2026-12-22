package shop

import "orders/internal/trade"

func (s *Store) exchange(customer string) int {
	currency := s.Terms[customer].Currency
	if currency == "USD" {
		return 100
	}
	return s.Rates[currency]
}
func convert(amount, rate int) int { return (amount*rate + 50) / 100 }
func basis(amount, points int) int { return (amount*points + 5000) / 10000 }

func (s *Store) post(key, action string, entry trade.Entry) {
	entry.Key, entry.Action, entry.Day = key, action, s.Day
	s.Journal = append(s.Journal, entry)
}
