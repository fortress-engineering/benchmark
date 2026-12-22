package usecase

import "orders/internal/forms"

type Directory interface {
	Country(locale, key string) string
	Region(country, book, key string) string
}

func (i Interactor) handle(b *Book, c Command) string {
	switch c.Op {
	case "route", "pack", "unpack":
		sale, ok := b.Sales[c.ID]
		if !ok {
			return "unknown_order"
		}
		if sale.Phase != "paid" {
			return "conflict"
		}
		if c.Op != "route" {
			return b.Manifest.Pack(c.ID, c.Parcel, c.Units, sale.Quantity, c.Op == "unpack")
		}
		return b.Manifest.Route(c.ID, forms.Address{Country: c.Country, Region: c.Region, Label: i.Gateway.Country(c.Locale, c.Country), Area: i.Gateway.Region(c.Country, c.Book, c.Region)})
	default:
		return b.process(c)
	}
}
