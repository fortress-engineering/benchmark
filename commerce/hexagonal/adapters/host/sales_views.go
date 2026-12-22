package host

import (
	"network/application"
	"network/sales"
	"network/wire"
)

func salesView(o *sales.Office, op, id string, version int) wire.Result {
	switch op {
	case "account":
		if b := o.Buyers[id]; b != nil {
			return row(id, b.Currency, b.Limit, b.Terms, b.Status, b.Exposure, o.Age(id).PastDue(), b.RealizedFX)
		}
	case "quota":
		if d := o.Deals[id]; d != nil {
			return row(id, d.Buyer, d.SKU, d.Price, d.Units, d.Available, d.Expiry)
		}
	case "pool":
		if p := o.Promotions[id]; p != nil {
			return row(id, p.SKU, p.Currency, p.Allowance, p.Rate, p.Remaining, p.Expiry)
		}
	case "offer":
		if f := o.Offers[id]; f != nil {
			fields := []any{f.Buyer, f.SKU, f.Site, f.Units, f.Tariff, f.Deal, f.Promo, f.List, f.Discount, f.Tax, f.Gross}
			if version != 1 {
				fields = append(fields, f.RateID, f.Base, f.Expiry, f.Status)
			}
			return row(id, fields...)
		}
	case "progress":
		if s := o.Sales[id]; s != nil {
			return row(id, s.Offer, s.Actor, s.Status, s.Picker, s.ShippedDay, s.DeliveredDay, s.Invoice)
		}
	case "receivable":
		if i := o.Invoices[id]; i != nil {
			return row(id, i.Sale, i.Buyer, i.Gross, i.Base, i.Due, i.PaidForeign, i.PaidBase, i.CashBase, i.Status)
		}
	case "receipt":
		if r := o.Receipts[id]; r != nil {
			return row(id, r.Buyer, r.Cashier, r.Amount, r.Unapplied)
		}
	case "allocation":
		if a := o.Applications[id]; a != nil {
			return row(id, a.Invoice, a.Receipt, a.Foreign, a.Principal, a.Cash, a.RateID, a.Actor)
		}
	case "age":
		if o.Buyers[id] != nil {
			a := o.Age(id)
			return row(id, a.NotDue, a.Days1to30, a.Days31to60, a.Older)
		}
	case "collection":
		if c := o.Cases[id]; c != nil {
			return row(id, c.Invoice, c.PromiseDay, c.PromisedPrincipal, c.Actor, c.Status)
		}
	case "history":
		if s := o.Statements[id]; s != nil {
			return row(id, s.Buyer, s.Day, s.Exposure, s.PastDue, s.RealizedFX, s.Unapplied)
		}
	}
	return reply(application.Missing)
}
