package commerce

import (
	"orders/internal/trade"
	"orders/internal/warranty"
)

func (d *Desk) shipped(id string) bool {
	order := d.sales[id]
	return order != nil && order.Stage() == "shipped"
}

func (d *Desk) exchange(c Command) string {
	w := c.Work
	switch c.Op {
	case "warrant":
		sale := d.sales[w.ID]
		if sale == nil {
			return "missing"
		}
		if !d.shipped(w.ID) {
			return "conflict"
		}
		return d.exchanges.Issue(w.ID, sale.Quantity(), w.Key, w.Actor, d.day, w.Day, w.Units)
	case "validate":
		return d.exchanges.Validate(w.Key, w.Actor, d.day, d.shipped)
	case "replace":
		return d.exchanges.Replace(w.Key, w.Units, d.shipped)
	default:
		return d.exchanges.Withdraw(w.Key)
	}
}

func (d *Desk) exchangeReport() trade.Service {
	authorizations := make(map[string]trade.Warranty)
	d.exchanges.Each(func(key string, auth warranty.Authorization) {
		authorizations[key] = trade.Warranty(auth)
	})
	return trade.Service{Warranties: authorizations}
}
