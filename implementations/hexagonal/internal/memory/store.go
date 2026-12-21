package memory

import "orders/internal/core"

type Inventory struct {
	data     core.State
	receipts map[string]int
}

func New() *Inventory                                { return &Inventory{core.Empty(), map[string]int{}} }
func (s *Inventory) View() core.State                { return s.data }
func (s *Inventory) Account(key string, active bool) { s.data.Customers[key] = active }
func (s *Inventory) Product(sku string, p core.Product, units int) {
	s.data.Products[sku] = p
	s.receipts[sku] += units
}
func (s *Inventory) Received(sku string) int { return s.receipts[sku] }
func (s *Inventory) Commit(o core.Order, e core.Event, change int) {
	p := s.data.Products[o.SKU]
	p.Stock += change
	s.data.Products[o.SKU] = p
	s.data.Orders[e.ID] = o
	s.data.Revenue += e.Amount
	s.data.History = append(s.data.History, e)
}
