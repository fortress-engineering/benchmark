package commerce

import "orders/internal/tables"

func (d *Desk) assure(c Command) string {
	dir := tables.Directory{}
	switch c.Op {
	case "budget":
		if c.Actor == "" || c.Role != "treasury" {
			return "forbidden"
		}
		if dir.Country("en", c.Country) == "" {
			return "invalid"
		}
		return d.care.SetLimit(c.Country, c.Points)
	case "inspect":
		order := d.sales[c.ID]
		if order == nil {
			return "unknown_order"
		}
		if order.Stage() != "returned" {
			return "conflict"
		}
		return d.returns.Inspect(c.ID, c.Actor, c.Role, order.Quantity(), c.Units)
	case "recover":
		return d.returns.Collect(c.ID, c.Actor, c.Role, c.Units)
	default:
		ticket := d.care.Find(c.Case)
		if ticket == nil {
			return "unknown_case"
		}
		if c.Op == "interpret" {
			return ticket.Translate(c.Actor, dir.Language(c.Locale, c.Language))
		}
		return ticket.Sign(c.Actor, c.Role)
	}
}
