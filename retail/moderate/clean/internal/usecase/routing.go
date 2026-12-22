package usecase

import "orders/internal/forms"

type Directory interface {
	Language(locale, key string) string
	Currency(locale, key string) string
	Country(locale, key string) string
	Region(country, book, key string) string
}

func (i Interactor) handle(b *Book, c Command) string {
	switch c.Op {
	case "purchase", "authorize", "void", "receive", "grade", "invoice", "settle":
		return b.procure(c)
	case "budget", "countersign", "interpret", "inspect", "recover":
		return i.govern(b, c)
	case "claim", "approve", "deny", "redeem":
		return i.support(b, c)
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
