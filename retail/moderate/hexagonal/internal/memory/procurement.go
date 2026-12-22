package memory

import "orders/internal/forms"

func (s *Inventory) HasBill(supplier, bill string) bool {
	for _, p := range s.data.Purchases {
		if p.Supplier == supplier && p.Bill == bill {
			return true
		}
	}
	return false
}
func (s *Inventory) Post(po string, p forms.Purchase, lot string, r forms.Lot, units int) {
	if s.data.Purchases == nil {
		s.data.Purchases = map[string]forms.Purchase{}
		s.data.Lots = map[string]forms.Lot{}
	}
	s.data.Purchases[po] = p
	if lot != "" {
		s.data.Lots[lot] = r
	}
	if units > 0 {
		item := s.data.Products[p.SKU]
		item.Stock += units
		s.Product(p.SKU, item, units)
	}
}
