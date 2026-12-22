package entity

import "orders/internal/trade"

// Ledger keeps obligations in settlement currency. Journal entries use
// base currency and preserve the rates frozen at quotation and receipt.
type Ledger struct {
	books trade.Finance
}

func (l Ledger) View() trade.Finance { return l.books }

func (l Ledger) exposure(customer string, today int) (open int, overdue bool) {
	for _, bill := range l.books.Invoices {
		if bill.Customer == customer && bill.Open > 0 {
			open += bill.Open
			if bill.Due < today {
				overdue = true
			}
		}
	}
	return open, overdue
}

func (l *Ledger) SetTerms(customer, currency string, limit, days, tax int) string {
	switch currency {
	case "USD", "EUR", "GBP":
	default:
		return "invalid"
	}
	if limit < 1 || limit > 1000000000 || days < 1 || days > 90 || tax < 0 || tax > 2500 {
		return "invalid"
	}
	terms, exists := l.books.Terms[customer]
	if exists {
		if terms.Currency != currency {
			return "conflict"
		}
		if open, _ := l.exposure(customer, 0); limit < open {
			return "capacity"
		}
	}
	if l.books.Terms == nil {
		l.books.Terms = make(map[string]trade.Terms)
	}
	terms.Currency, terms.Limit, terms.Days, terms.TaxRate = currency, limit, days, tax
	l.books.Terms[customer] = terms
	return "ok"
}

func (l Ledger) Suspend(customer string, frozen bool) string {
	terms, exists := l.books.Terms[customer]
	if !exists {
		return "missing"
	}
	if terms.Frozen == frozen {
		return "conflict"
	}
	terms.Frozen = frozen
	l.books.Terms[customer] = terms
	return "ok"
}

func (l *Ledger) SetRate(currency string, rate int) string {
	if (currency != "EUR" && currency != "GBP") || rate < 1 || rate > 1000 {
		return "invalid"
	}
	if l.books.Rates == nil {
		l.books.Rates = make(map[string]int)
	}
	l.books.Rates[currency] = rate
	return "ok"
}

func (l Ledger) rate(currency string) int {
	if currency == "USD" {
		return 100
	}
	return l.books.Rates[currency]
}

func basisPoints(amount, points int) int {
	return (amount*points + 5000) / 10000
}

func (l *Ledger) Quote(key, customer, order string, sale Sale, amount, until, discount, today int) string {
	t, found := l.books.Terms[customer]
	if !found {
		return "missing"
	}
	if sale.Phase != "shipped" || sale.Buyer != customer {
		return "conflict"
	}
	if key == "" {
		return "invalid"
	}
	if _, used := l.books.Offers[key]; used {
		return "duplicate"
	}
	if amount < 1 || amount > 1000000 || until < today || until > 365000 || discount < 0 || discount > 5000 {
		return "invalid"
	}
	rate := l.rate(t.Currency)
	if rate == 0 {
		return "missing"
	}
	net := amount - basisPoints(amount, discount)
	if l.books.Offers == nil {
		l.books.Offers = make(map[string]trade.Offer)
	}
	l.books.Offers[key] = trade.Offer{
		Customer: customer, Order: order, Status: "quoted", Until: until,
		Net: net, Tax: basisPoints(net, t.TaxRate), Rate: rate,
	}
	return "ok"
}

func (l Ledger) Revoke(key string) string {
	q, exists := l.books.Offers[key]
	if !exists {
		return "missing"
	}
	if q.Status != "quoted" {
		return "conflict"
	}
	q.Status = "revoked"
	l.books.Offers[key] = q
	return "ok"
}

func (l *Ledger) Bill(key string, today int, active bool, sale Sale) string {
	if today < l.books.ClosedThrough {
		return "closed"
	}
	q, found := l.books.Offers[key]
	if !found {
		return "missing"
	}
	if q.Status != "quoted" {
		return "conflict"
	}
	if today > q.Until {
		return "expired"
	}
	t := l.books.Terms[q.Customer]
	if !active || t.Frozen {
		return "inactive"
	}
	if sale.Phase != "shipped" {
		return "conflict"
	}
	open, overdue := l.exposure(q.Customer, today)
	if overdue {
		return "overdue"
	}
	gross := q.Net + q.Tax
	if gross > t.Limit-open {
		return "capacity"
	}

	if l.books.Invoices == nil {
		l.books.Invoices = make(map[string]trade.Invoice)
	}
	q.Status = "billed"
	l.books.Offers[key] = q
	l.books.Invoices[key] = trade.Invoice{Customer: q.Customer, Open: gross, Due: today + t.Days}
	debt, tax := baseValue(gross, q.Rate), baseValue(q.Tax, q.Rate)
	l.post(trade.Entry{Action: "bill", Key: key, Day: today, Debtors: debt, Tax: -tax, Income: tax - debt})
	return "ok"
}
