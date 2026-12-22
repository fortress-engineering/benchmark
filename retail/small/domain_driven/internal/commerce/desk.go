package commerce

import (
	"orders/internal/notifications"
	"orders/internal/sales"
	"orders/internal/warehouse"
	"orders/internal/warranty"
)

type Desk struct {
	exchanges *warranty.Register
	day       int
	outbox    notifications.Outbox
	members   map[string]bool
	stock     map[string]*warehouse.Item
	sales     map[string]*sales.Order
	journal   []Event
}

func Open() *Desk {
	return &Desk{warranty.Open(), 0, notifications.New(), map[string]bool{}, map[string]*warehouse.Item{}, map[string]*sales.Order{}, []Event{}}
}

type Response struct {
	Code  string
	State State
}

func (d *Desk) Receive(c Command) Response {
	code := d.execute(c)
	state := Empty()
	state.Service = d.exchangeReport()
	state.Day = d.day
	state.Deadlines = map[string]int{}
	state.Holds = map[string]bool{}
	state.Subscriptions = d.outbox.Subscribed
	state.Notices = map[string]Notice{}
	for id, n := range d.outbox.Queue {
		state.Notices[id] = Notice{n.Customer, n.Attempts, n.Status}
	}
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
		if o.Due() > 0 {
			state.Deadlines[id] = o.Due()
		}
		if o.Held() {
			state.Holds[id] = true
		}
		state.Orders[id] = Order{o.Buyer(), o.Item(), o.Quantity(), int(o.Amount()), o.Stage()}
	}
	return Response{code, state}
}
func (d *Desk) execute(c Command) string {
	item := d.stock[c.SKU]
	switch c.Op {
	case "warrant", "validate", "withdraw", "replace":
		return d.exchange(c)
	case "schedule", "amend", "hold", "release":
		return d.revise(c)
	case "advance":
		return d.advance(c.Day)
	case "subscribe":
		if _, ok := d.members[c.Customer]; !ok {
			return "unknown_customer"
		}
		d.outbox.Subscribe(c.Customer, c.Active)
	case "deliver", "retry":
		return d.outbox.Attempt(c.ID, c.Op == "retry", c.Failed)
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
		if event.Action == "ship" {
			d.outbox.Shipped(c.ID, order.Buyer())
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
