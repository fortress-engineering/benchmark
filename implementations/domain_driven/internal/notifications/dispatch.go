// Package notifications coordinates opt-in and delivery independently from sales.
package notifications

type Delivery struct {
	Customer string
	Attempts int
	Status   string
}
type Outbox struct {
	Subscribed map[string]bool
	Queue      map[string]Delivery
}

func New() Outbox { return Outbox{map[string]bool{}, map[string]Delivery{}} }

func (b Outbox) Subscribe(customer string, on bool) {
	if on {
		b.Subscribed[customer] = true
	} else {
		delete(b.Subscribed, customer)
	}
}
func (b Outbox) Shipped(order, customer string) {
	if b.Subscribed[customer] {
		b.Queue[order] = Delivery{Customer: customer, Status: "pending"}
	}
}
func (b Outbox) Attempt(id string, retry, failed bool) string {
	d, found := b.Queue[id]
	if !found {
		return "unknown_notice"
	}
	if retry {
		if d.Status != "dead" {
			return "conflict"
		}
		d = Delivery{Customer: d.Customer, Status: "pending"}
	} else {
		if d.Status != "pending" {
			return "conflict"
		}
		d.Attempts++
		switch {
		case !failed:
			d.Status = "delivered"
		case d.Attempts == 3:
			d.Status = "dead"
		}
	}
	b.Queue[id] = d
	return "ok"
}
