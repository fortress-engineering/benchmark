package main

import (
	"fmt"
	"network/decision"
	"network/wire"
)

func (o salesOffice) read(c wire.Command) (wire.Result, bool) {
	id, l, q := c.ID, o.Ledger, o.Catalog
	switch c.Op {
	case "account":
		if b := l.Buyers[id]; b != nil {
			return row(id, "%s:%d:%d:%s:%d:%d:%d", b.Currency, b.Limit, b.Terms, b.Status, b.Exposure, l.Age(id, o.Today).PastDue(), b.RealizedFX), true
		}
	case "quota":
		if d := q.Deals[id]; d != nil {
			return row(id, "%s:%s:%d:%d:%d:%d", d.Buyer, d.SKU, d.Price, d.Units, d.Available, d.Expiry), true
		}
	case "pool":
		if p := q.Pools[id]; p != nil {
			return row(id, "%s:%s:%d:%d:%d:%d", p.SKU, p.Currency, p.Allowance, p.Rate, p.Remaining, p.Expiry), true
		}
	case "offer":
		if a := q.Offers[id]; a != nil {
			r := row(id, "%s:%s:%s:%d:%s:%s:%s:%d:%d:%d:%d", a.Buyer, a.SKU, a.Site, a.Units, a.Tariff, optional(a.Deal), optional(a.Promo), a.List, a.Discount, a.Tax, a.Gross)
			if c.Version != 1 {
				r.Rows[id] += fmt.Sprintf(":%s:%d:%d:%s", a.RateID, a.Base, a.Expiry, a.Status)
			}
			return r, true
		}
	case "progress":
		if s := o.Orders[id]; s != nil {
			return row(id, "%s:%s:%s:%s:%d:%d:%s", s.Offer, s.Origin, s.Status, optional(s.Picker), s.ShippedDay, s.DeliveredDay, optional(s.Invoice)), true
		}
	case "receivable":
		if i := l.Invoices[id]; i != nil {
			return row(id, "%s:%s:%d:%d:%d:%d:%d:%d:%s", i.Sale, i.Buyer, i.Gross, i.Base, i.Due, i.PaidForeign, i.PaidBase, i.CashBase, i.Status), true
		}
	case "receipt":
		if r := l.Receipts[id]; r != nil {
			return row(id, "%s:%s:%d:%d", r.Buyer, r.Cashier, r.Amount, r.Unapplied), true
		}
	case "allocation":
		if a := l.Applications[id]; a != nil {
			return row(id, "%s:%s:%d:%d:%d:%s:%s", a.Invoice, a.Receipt, a.Foreign, a.Principal, a.Cash, a.RateID, a.Actor), true
		}
	case "age":
		if l.Buyers[id] != nil {
			a := l.Age(id, o.Today)
			return row(id, "%d:%d:%d:%d", a.Current, a.FirstMonth, a.SecondMonth, a.Older), true
		}
	case "collection":
		if p := l.Cases[id]; p != nil {
			return row(id, "%s:%d:%d:%s:%s", p.Invoice, p.Day, p.Principal, p.Actor, p.Status), true
		}
	case "history":
		if s := l.Statements[id]; s != nil {
			return row(id, "%s:%d:%d:%d:%d:%d", s.Buyer, s.Day, s.Exposure, s.PastDue, s.RealizedFX, s.Unapplied), true
		}
	default:
		return wire.Result{}, false
	}
	return answer(decision.Missing), true
}
