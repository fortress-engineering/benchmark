package memory

import "orders/internal/trade"

func (s *Inventory) SaveWarranty(key string, w trade.Warranty) {
	if s.data.Warranties == nil {
		s.data.Warranties = make(map[string]trade.Warranty)
	}
	s.data.Warranties[key] = w
}
