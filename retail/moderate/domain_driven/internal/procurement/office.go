package procurement

import "orders/internal/forms"

// Office maintains uniqueness across purchase orders. A bill is unique per supplier.
type invoice struct{ supplier, ref string }
type Office struct {
	orders map[string]*Order
	used   map[string]bool
	bills  map[invoice]bool
}

func Open() *Office                     { return &Office{map[string]*Order{}, map[string]bool{}, map[invoice]bool{}} }
func (o *Office) Find(id string) *Order { return o.orders[id] }
func (o *Office) Request(id, user, supplier, sku string, n, price int) string {
	if supplier == "" || id == "" || n <= 0 || price <= 0 || n > 1000000 || price > 1000000 {
		return "invalid"
	}
	if o.Find(id) != nil {
		return "duplicate"
	}
	order := forms.Purchase{Buyer: user, SKU: sku, Units: n, Price: price, Supplier: supplier, Status: "draft"}
	o.orders[id] = &Order{id, order, map[string]*forms.Lot{}}
	return "ok"
}
func (o *Office) Unload(order *Order, lot, user string, n int) string {
	if order.data.Status != "approved" {
		return "conflict"
	}
	if n <= 0 || lot == "" || n > order.data.Units-order.data.Received {
		return "invalid"
	}
	if o.used[lot] {
		return "duplicate"
	}
	o.used[lot] = true
	order.arrivals[lot] = &forms.Lot{PO: order.id, Receiver: user, Units: n}
	order.data.Received += n
	return "ok"
}
func (o *Office) Reconcile(order *Order, bill string, cents int) string {
	p := &order.data
	if p.Status != "graded" {
		return "conflict"
	}
	if bill == "" || p.Accepted*p.Price != cents {
		return "mismatch"
	}
	key := invoice{p.Supplier, bill}
	if o.bills[key] {
		return "duplicate"
	}
	o.bills[key] = true
	p.Status = "invoiced"
	p.Bill = bill
	p.Invoiced = cents
	return "ok"
}
func (o *Office) Snapshot() forms.Supply {
	v := forms.Supply{Purchases: map[string]forms.Purchase{}, Lots: map[string]forms.Lot{}}
	for id, p := range o.orders {
		v.Purchases[id] = p.data
		for key, lot := range p.arrivals {
			v.Lots[key] = *lot
		}
	}
	return v
}
