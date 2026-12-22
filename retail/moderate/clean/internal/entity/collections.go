package entity

import "orders/internal/trade"

func (l Ledger) Dispute(key string, active bool) string {
	bill, found := l.books.Invoices[key]
	if !found {
		return "missing"
	}
	if bill.Open <= 0 || bill.Disputed == active {
		return "conflict"
	}
	bill.Disputed = active
	l.books.Invoices[key] = bill
	return "ok"
}

func (l Ledger) Remind(key string, today int) string {
	bill, found := l.books.Invoices[key]
	if !found {
		return "missing"
	}
	if bill.Open <= 0 || bill.Disputed {
		return "conflict"
	}
	if today <= bill.Due {
		return "early"
	}
	if bill.Last == today {
		return "duplicate"
	}
	bill.Notices++
	bill.Last = today
	l.books.Invoices[key] = bill
	return "ok"
}

func (l *Ledger) WriteOff(key string, today int, manager bool) string {
	if today < l.books.ClosedThrough {
		return "closed"
	}
	bill, found := l.books.Invoices[key]
	if !found {
		return "missing"
	}
	if bill.Open <= 0 || bill.Disputed || bill.Notices < 2 {
		return "conflict"
	}
	if !manager {
		return "forbidden"
	}
	loss := baseValue(bill.Open, l.books.Offers[key].Rate)
	bill.Written = true
	bill.Open = 0
	l.books.Invoices[key] = bill
	l.post(trade.Entry{Action: "forgive", Key: key, Day: today, Debtors: -loss, Loss: loss})
	return "ok"
}
