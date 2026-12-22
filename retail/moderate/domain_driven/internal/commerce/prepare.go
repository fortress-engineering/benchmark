package commerce

import (
	"orders/internal/forms"
	"orders/internal/tables"
)

func (d *Desk) prepare(c Command) string {
	sale := d.sales[c.ID]
	if sale == nil {
		return "unknown_order"
	}
	if sale.Stage() != "paid" {
		return "conflict"
	}
	if c.Op == "route" {
		directory := tables.Directory{}
		to := forms.Address{Country: c.Country, Region: c.Region, Label: directory.Country(c.Locale, c.Country), Area: directory.Region(c.Country, c.Book, c.Region)}
		return d.shipping.Assign(c.ID, sale.Quantity(), to)
	}
	return d.shipping.Adjust(c.ID, c.Parcel, c.Units, c.Op == "unpack")
}
