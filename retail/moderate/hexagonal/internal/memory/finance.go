package memory

import "orders/internal/trade"

// Allocate a projection on its first write, retaining explicit zero entries.
func put[T any](table *map[string]T, key string, value T) {
	if *table == nil {
		*table = make(map[string]T)
	}
	(*table)[key] = value
}

func (s *Inventory) SaveTerms(customer string, t trade.Terms) {
	put(&s.data.Terms, customer, t)
}

func (s *Inventory) SaveRate(currency string, rate int) {
	put(&s.data.Rates, currency, rate)
}

func (s *Inventory) SaveOffer(key string, o trade.Offer) {
	put(&s.data.Offers, key, o)
}

func (s *Inventory) SaveInvoice(key string, i trade.Invoice) {
	put(&s.data.Invoices, key, i)
}

func (s *Inventory) SaveStatement(key, receipt string) {
	put(&s.data.Statements, key, receipt)
}

func (s *Inventory) CloseThrough(day int) {
	s.data.ClosedThrough = day
}

func (s *Inventory) Issue(e trade.Entry, o trade.Offer, i trade.Invoice) {
	s.SaveOffer(e.Key, o)
	s.SaveInvoice(e.Key, i)
	s.data.Journal = append(s.data.Journal, e)
}

func (s *Inventory) Deposit(e trade.Entry, r trade.Receipt) {
	put(&s.data.Receipts, e.Key, r)
	s.data.Journal = append(s.data.Journal, e)
}

func (s *Inventory) Allocate(e trade.Entry, a trade.Allocation, i trade.Invoice, r trade.Receipt) {
	put(&s.data.Allocations, e.Key, a)
	s.SaveInvoice(a.Invoice, i)
	s.data.Receipts[a.Receipt] = r
	s.data.Journal = append(s.data.Journal, e)
}

func (s *Inventory) WriteOff(e trade.Entry, i trade.Invoice) {
	s.SaveInvoice(e.Key, i)
	s.data.Journal = append(s.data.Journal, e)
}
