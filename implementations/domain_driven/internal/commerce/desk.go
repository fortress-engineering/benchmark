package commerce

import (
	"orders/internal/sales"
	"orders/internal/warehouse"
)

type Desk struct {
	members map[string]bool
	stock   map[string]*warehouse.Item
	sales   map[string]*sales.Order
	journal []Event
}

func Open() *Desk {
	return &Desk{map[string]bool{}, map[string]*warehouse.Item{}, map[string]*sales.Order{}, []Event{}}
}

type Response struct {
	Code  string
	State State
}

func (d *Desk) Receive(c Command) Response {
	code := d.execute(c)
	state := Empty()
	state.History = d.journal
	for _, event := range d.journal {
		state.Revenue += event.Amount
	}
	for customer, active := range d.members {
		state.Customers[customer] = active
	}
	for sku, item := range d.stock {
		state.Products[sku] = Product{item.Price(), item.Available()}
	}
	for id, o := range d.sales {
		state.Orders[id] = Order{o.Buyer(), o.Item(), o.Quantity(), int(o.Amount()), o.Stage()}
	}
	return Response{code, state}
}
func (d *Desk) execute(c Command) string {
	item := d.stock[c.SKU]
	switch c.Op {
	case "account":
		if c.Customer == "" {
			return "invalid"
		}
		d.members[c.Customer] = c.Active
	case "list":
		if c.SKU == "" {
			return "invalid"
		}
		if item == nil {
			item = &warehouse.Item{}
		}
		if result := item.Reprice(c.Price); result != "ok" {
			return result
		}
		d.stock[c.SKU] = item
	case "restock":
		if item == nil {
			return "unknown_product"
		}
		return item.Receive(c.Units)
	case "place":
		if c.ID == "" || c.Units <= 0 || c.Units > 10000 {
			return "invalid"
		}
		if d.sales[c.ID] != nil {
			return "duplicate"
		}
		if !d.members[c.Customer] {
			return "inactive"
		}
		if item == nil {
			return "unknown_product"
		}
		if !item.Hold(c.Units) {
			return "shortage"
		}
		d.sales[c.ID] = sales.Reserve(c.Customer, c.SKU, c.Units, item.Price())
		d.journal = append(d.journal, Event{c.ID, c.Op, 0})
	case "pay", "cancel", "return", "ship":
		order := d.sales[c.ID]
		if order == nil {
			return "unknown_order"
		}
		event, code := order.Apply(c.Op, c.Declined)
		if code != "ok" {
			return code
		}
		if event.Released > 0 {
			d.stock[order.Item()].Release(event.Released)
		}
		d.journal = append(d.journal, Event{c.ID, event.Action, int(event.Payment)})
	case "report":
	default:
		return "unknown_operation"
	}
	return "ok"
}
