package commerce

import "orders/internal/trade"

func (d *Desk) active(customer string) bool { return d.members[customer] }

func (d *Desk) shipment(order, customer string) string {
	sale := d.sales[order]
	if sale == nil {
		return "missing"
	}
	if sale.Buyer() != customer || !d.shipped(order) {
		return "conflict"
	}
	return "ok"
}

func (d *Desk) billing(c Command) string {
	w, b := c.Work, d.books
	switch c.Op {
	case "terms":
		if !d.active(w.Customer) {
			return "inactive"
		}
		return b.Agree(w.Customer, w.Currency, w.Limit, w.Day, w.Rate)
	case "suspend":
		return b.Suspend(w.Customer, w.Active)
	case "rate":
		return b.PublishRate(w.Currency, w.Rate)
	case "offer":
		return b.Offer(w.Customer, w.ID, w.Key, w.Amount, w.Rate, w.Day, d.day, d.shipment)
	case "revoke":
		return b.Revoke(w.Key)
	case "bill":
		return b.Bill(w.Key, d.day, d.active, d.shipped)
	case "deposit":
		return b.Deposit(w.Customer, w.Key, w.Amount, d.day)
	case "match":
		return b.Match(w.Key, w.Ref, w.From, w.Amount, d.day)
	case "unmatch":
		return b.Unmatch(w.Key, d.day)
	case "dispute":
		return b.Dispute(w.Key, w.Active)
	case "chase":
		return b.Remind(w.Key, d.day)
	case "forgive":
		return b.WriteOff(w.Key, w.Role, w.Actor, d.day)
	case "statement":
		return b.Reconcile(w.Key, w.Ref, w.Amount)
	default:
		return b.Close(w.Day, d.day)
	}
}

func (d *Desk) financialReport() trade.Finance {
	s := d.books.Snapshot()
	f := trade.Finance{
		Terms: make(map[string]trade.Terms), Rates: s.Rates,
		Offers: make(map[string]trade.Offer), Invoices: make(map[string]trade.Invoice),
		Receipts: make(map[string]trade.Receipt), Allocations: make(map[string]trade.Allocation),
		Statements: s.Statements, ClosedThrough: s.ClosedThrough,
	}
	for key, t := range s.Terms {
		f.Terms[key] = trade.Terms(t)
	}
	for key, q := range s.Offers {
		f.Offers[key] = trade.Offer(q)
	}
	for key, v := range s.Invoices {
		f.Invoices[key] = trade.Invoice(v)
	}
	for key, r := range s.Receipts {
		f.Receipts[key] = trade.Receipt(r)
	}
	for key, a := range s.Allocations {
		f.Allocations[key] = trade.Allocation(a)
	}
	for _, p := range s.Journal {
		f.Journal = append(f.Journal, trade.Entry(p))
	}
	return f
}
