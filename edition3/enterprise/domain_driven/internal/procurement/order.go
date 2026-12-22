package procurement

import "orders/internal/forms"

type Order struct {
	id       string
	data     forms.Purchase
	arrivals map[string]*forms.Lot
}

func (o *Order) SKU() string { return o.data.SKU }
func (o *Order) Authorize(manager string, cancel bool) string {
	p := &o.data
	if manager == p.Buyer {
		return "forbidden"
	}
	switch p.Status {
	case "approved":
		if !cancel || len(o.arrivals) > 0 {
			return "conflict"
		}
	case "draft":
	default:
		return "conflict"
	}
	p.Approver = manager
	p.Status = "approved"
	if cancel {
		p.Status = "void"
	}
	return "ok"
}
func (o *Order) Grade(lot, inspector string, n int, receive func(int) string) string {
	a := o.arrivals[lot]
	if a == nil {
		return "unknown_lot"
	}
	if inspector == a.Receiver {
		return "forbidden"
	}
	if a.Inspector != "" {
		return "conflict"
	}
	if n < 0 || n > a.Units {
		return "invalid"
	}
	if n > 0 && receive(n) != "ok" {
		return "capacity"
	}
	a.Inspector = inspector
	a.Accepted = n
	o.data.Accepted += n
	o.data.Rejected += a.Units - n
	if o.data.Accepted+o.data.Rejected == o.data.Units {
		o.data.Status = "graded"
	}
	return "ok"
}
func (o *Order) Pay(user string) string {
	if user == o.data.Buyer || user == o.data.Approver {
		return "forbidden"
	}
	if o.data.Status != "invoiced" {
		return "conflict"
	}
	o.data.Status = "settled"
	return "ok"
}
