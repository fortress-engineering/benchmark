// Package core defines the driving port and transactional business store port.
// Calls are serialized. View is borrowed read-only until the next command.
package core

type Commands interface{ Handle(Command) (string, State) }
type Store interface {
	WarrantyRegister
	View() State
	Schedule(string, int)
	SetDay(int)
	Hold(string, bool)
	Subscribe(string, bool)
	SaveNotice(string, Notice)
	Account(string, bool)
	Product(string, Product, int)
	Received(string) int
	Commit(Order, Event, int)
}
type service struct{ store Store }

func New(s Store) Commands { return service{s} }
func (s service) Handle(c Command) (string, State) {
	code := s.execute(c)
	return code, s.store.View()
}
func (s service) execute(c Command) string {
	data := s.store.View()
	p, listed := data.Products[c.SKU]
	switch c.Op {
	case "warrant", "validate", "replace", "withdraw":
		return s.warranty(c.Op, c.Work, data)
	case "schedule", "hold", "release", "amend":
		return s.revise(c, data)
	case "advance":
		return s.expire(c.Day, data)
	case "subscribe", "deliver", "retry":
		return s.outbox(c, data)
	case "report":
		return "ok"
	case "account":
		if c.Customer == "" {
			return "invalid"
		}
		s.store.Account(c.Customer, c.Active)
	case "list":
		if c.SKU == "" || c.Price <= 0 || c.Price > 1000000 {
			return "invalid"
		}
		p.Price = c.Price
		s.store.Product(c.SKU, p, 0)
	case "restock":
		if !listed {
			return "unknown_product"
		}
		if c.Units <= 0 || c.Units > 1000000-s.store.Received(c.SKU) {
			return "invalid"
		}
		p.Stock += c.Units
		s.store.Product(c.SKU, p, c.Units)
	case "place":
		if len(c.ID) == 0 || c.Units < 1 || c.Units > 10000 {
			return "invalid"
		}
		if _, exists := data.Orders[c.ID]; exists {
			return "duplicate"
		}
		if !data.Customers[c.Customer] {
			return "inactive"
		}
		if !listed {
			return "unknown_product"
		}
		if p.Stock < c.Units {
			return "shortage"
		}
		amount := quote(p, c.Units)
		s.store.Commit(Order{c.Customer, c.SKU, c.Units, amount, "reserved"}, Event{c.ID, c.Op, 0}, -c.Units)
	case "ship", "cancel", "return", "pay":
		return s.advance(c, data)
	default:
		return "unknown_operation"
	}
	return "ok"
}

var steps = map[string]map[string]string{
	"reserved": {"pay": "paid", "cancel": "cancelled"},
	"paid":     {"ship": "shipped", "cancel": "cancelled"},
	"shipped":  {"return": "returned"},
}

func (s service) advance(c Command, d State) string {
	order, ok := d.Orders[c.ID]
	if !ok {
		return "unknown_order"
	}
	next, ok := steps[order.Status][c.Op]
	if !ok {
		return "conflict"
	}
	event := Event{ID: c.ID, Action: c.Op}
	stock := 0
	if next == "paid" {
		if c.Declined {
			return "declined"
		}
		event.Amount = order.Total
	}
	if next == "returned" || next == "cancelled" {
		stock = order.Units
		if order.Status != "reserved" {
			event.Amount = -order.Total
		}
	}
	if next == "shipped" {
		if d.Holds[c.ID] {
			return "held"
		}
		if d.Subscriptions[order.Customer] {
			s.store.SaveNotice(c.ID, Notice{Customer: order.Customer, Status: "pending"})
		}
	}
	s.store.Schedule(c.ID, 0)
	s.store.Hold(c.ID, false)
	order.Status = next
	s.store.Commit(order, event, stock)
	return "ok"
}
