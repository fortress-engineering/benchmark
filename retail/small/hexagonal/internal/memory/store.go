package memory

import "orders/internal/core"

type Inventory struct {
	data     core.State
	receipts map[string]int
}

func New() *Inventory {
	view := core.Empty()
	view.Deadlines = map[string]int{}
	view.Holds = map[string]bool{}
	view.Subscriptions = map[string]bool{}
	view.Notices = map[string]core.Notice{}
	return &Inventory{view, map[string]int{}}
}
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

func (s *Inventory) Schedule(id string, day int) {
	if day == 0 {
		delete(s.data.Deadlines, id)
	} else {
		s.data.Deadlines[id] = day
	}
}
func (s *Inventory) SetDay(day int) { s.data.Day = day }
func (s *Inventory) Hold(id string, on bool) {
	if on {
		s.data.Holds[id] = true
	} else {
		delete(s.data.Holds, id)
	}
}
func (s *Inventory) Subscribe(id string, on bool) {
	if on {
		s.data.Subscriptions[id] = true
	} else {
		delete(s.data.Subscriptions, id)
	}
}
func (s *Inventory) SaveNotice(id string, n core.Notice) { s.data.Notices[id] = n }
