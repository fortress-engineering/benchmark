package entity

import "orders/internal/trade"

func baseValue(amount, rate int) int {
	return (amount*rate + 50) / 100
}

// Rounded balance changes telescope even when split into many small payments.
func reduction(balance, applied, rate int) int {
	return baseValue(balance, rate) - baseValue(balance-applied, rate)
}

func (l *Ledger) post(e trade.Entry) {
	if e.Debtors+e.Bank+e.Holding+e.Income+e.Tax+e.FX+e.Loss != 0 {
		panic("unbalanced posting")
	}
	l.books.Journal = append(l.books.Journal, e)
}

func (l *Ledger) Deposit(key, customer string, amount, today int) string {
	if today < l.books.ClosedThrough {
		return "closed"
	}
	terms, found := l.books.Terms[customer]
	if !found {
		return "missing"
	}
	if key == "" {
		return "invalid"
	}
	if _, used := l.books.Receipts[key]; used {
		return "duplicate"
	}
	if amount < 1 || amount > 10000000 {
		return "invalid"
	}
	rate := l.rate(terms.Currency)
	if rate == 0 {
		return "missing"
	}
	if l.books.Receipts == nil {
		l.books.Receipts = make(map[string]trade.Receipt)
	}
	l.books.Receipts[key] = trade.Receipt{Customer: customer, Free: amount, Rate: rate, Amount: amount}
	value := baseValue(amount, rate)
	l.post(trade.Entry{Action: "deposit", Key: key, Day: today, Bank: value, Holding: -value})
	return "ok"
}

func (l *Ledger) Apply(key, invoice, receipt string, amount, today int) string {
	if today < l.books.ClosedThrough {
		return "closed"
	}
	if key == "" {
		return "invalid"
	}
	if _, used := l.books.Allocations[key]; used {
		return "duplicate"
	}
	bill, billed := l.books.Invoices[invoice]
	payment, paid := l.books.Receipts[receipt]
	if !billed || !paid {
		return "missing"
	}
	if bill.Customer != payment.Customer {
		return "mismatch"
	}
	if bill.Disputed {
		return "conflict"
	}
	if amount <= 0 || amount > bill.Open || amount > payment.Free {
		return "capacity"
	}
	debt := reduction(bill.Open, amount, l.books.Offers[invoice].Rate)
	cash := reduction(payment.Free, amount, payment.Rate)
	bill.Open -= amount
	payment.Free -= amount
	if l.books.Allocations == nil {
		l.books.Allocations = make(map[string]trade.Allocation)
	}
	l.books.Allocations[key] = trade.Allocation{Invoice: invoice, Receipt: receipt, Amount: amount, Debt: debt, Cash: cash}
	l.books.Invoices[invoice], l.books.Receipts[receipt] = bill, payment
	l.post(trade.Entry{Action: "match", Key: key, Day: today, Debtors: -debt, Holding: cash, FX: debt - cash})
	return "ok"
}

// A later match on either side must be unwound first. Only journal order
// can distinguish multiple matches made on the same day.
func (l Ledger) reversible(key string, a trade.Allocation) bool {
	for i := len(l.books.Journal) - 1; i >= 0; i-- {
		e := l.books.Journal[i]
		if e.Action != "match" {
			continue
		}
		if e.Key == key {
			return true
		}
		later := l.books.Allocations[e.Key]
		if !later.Reversed && (a.Invoice == later.Invoice || a.Receipt == later.Receipt) {
			return false
		}
	}
	return false
}

func (l *Ledger) Reverse(key string, today int) string {
	if today < l.books.ClosedThrough {
		return "closed"
	}
	a, found := l.books.Allocations[key]
	if !found {
		return "missing"
	}
	bill := l.books.Invoices[a.Invoice]
	if a.Reversed || bill.Written {
		return "conflict"
	}
	if !l.reversible(key, a) {
		return "sequence"
	}
	payment := l.books.Receipts[a.Receipt]
	bill.Open += a.Amount
	payment.Free += a.Amount
	a.Reversed = true
	l.books.Invoices[a.Invoice], l.books.Receipts[a.Receipt] = bill, payment
	l.books.Allocations[key] = a
	l.post(trade.Entry{Action: "unmatch", Key: key, Day: today, Debtors: a.Debt, Holding: -a.Cash, FX: a.Cash - a.Debt})
	return "ok"
}

func (l *Ledger) Reconcile(key, receipt string, amount int) string {
	if key == "" {
		return "invalid"
	}
	if _, used := l.books.Statements[key]; used {
		return "duplicate"
	}
	payment, found := l.books.Receipts[receipt]
	if !found {
		return "missing"
	}
	for _, ref := range l.books.Statements {
		if ref == receipt {
			return "conflict"
		}
	}
	if baseValue(payment.Amount, payment.Rate) != amount {
		return "mismatch"
	}
	if l.books.Statements == nil {
		l.books.Statements = make(map[string]string)
	}
	l.books.Statements[key] = receipt
	return "ok"
}

func (l *Ledger) Close(day, today int) string {
	if day <= l.books.ClosedThrough || day > today+1 {
		return "invalid"
	}
	// Reconcile enforces one statement per receipt and forbids orphan statements.
	if len(l.books.Statements) != len(l.books.Receipts) {
		return "unmatched"
	}
	for _, bill := range l.books.Invoices {
		if bill.Disputed {
			return "conflict"
		}
	}
	l.books.ClosedThrough = day
	return "ok"
}
