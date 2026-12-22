package commerce

import "orders/internal/tables"

func (d *Desk) support(c Command) string {
	if c.Op == "claim" {
		o := d.sales[c.ID]
		if o == nil {
			return "unknown_order"
		}
		if o.Stage() != "shipped" && o.Stage() != "returned" {
			return "conflict"
		}
		if _, ok := d.shipping.Snapshot().Routes[c.ID]; !ok {
			return "unrouted"
		}
		currency := tables.Directory{}.Currency(c.Locale, c.Currency)
		return d.care.File(d.shipping.Snapshot().Routes[c.ID].Country, c.Case, c.ID, c.Actor, currency, d.day, c.Points, int(o.Amount()))
	}
	t := d.care.Find(c.Case)
	if t == nil {
		return "unknown_case"
	}
	if c.Op == "redeem" {
		return t.Redeem(c.Actor)
	}
	return t.Assess(c.Actor, c.Role, d.day, c.Op == "approve", d.care.Governed(t))
}
