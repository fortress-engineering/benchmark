package core

import "orders/internal/trade"

// Each call commits the adjusted records and their journal entry as a unit.
// For a bill and its invoice the entry key is also the offer key.
type Books interface {
	Issue(trade.Entry, trade.Offer, trade.Invoice)
	Deposit(trade.Entry, trade.Receipt)
	Allocate(trade.Entry, trade.Allocation, trade.Invoice, trade.Receipt)
	WriteOff(trade.Entry, trade.Invoice)
}

func converted(amount, rate int) int { return (amount*rate + 50) / 100 }

func postEntry(out Books, op string, w trade.Input, d State) string {
	if d.Day < d.ClosedThrough {
		return "closed"
	}
	entry := trade.Entry{Action: op, Key: w.Key, Day: d.Day}
	switch op {
	case "bill":
		return issue(out, d, entry)
	case "deposit":
		terms, found := d.Terms[w.Customer]
		if !found {
			return "missing"
		}
		if w.Key == "" {
			return "invalid"
		}
		if _, used := d.Receipts[w.Key]; used {
			return "duplicate"
		}
		if w.Amount < 1 || w.Amount > 10_000_000 {
			return "invalid"
		}
		rate := spotRate(d, terms.Currency)
		if rate == 0 {
			return "missing"
		}
		entry.Bank = converted(w.Amount, rate)
		entry.Holding = -entry.Bank
		out.Deposit(entry, trade.Receipt{Customer: w.Customer, Amount: w.Amount, Free: w.Amount, Rate: rate})
	case "match":
		return matchReceipt(out, w, d, entry)
	case "unmatch":
		return reverseMatch(out, d, entry)
	case "forgive":
		inv, found := d.Invoices[w.Key]
		if !found {
			return "missing"
		}
		if inv.Open == 0 || inv.Disputed || inv.Notices < 2 {
			return "conflict"
		}
		if w.Role != "manager" || w.Actor == "" {
			return "forbidden"
		}
		entry.Loss = converted(inv.Open, d.Offers[w.Key].Rate)
		entry.Debtors = -entry.Loss
		inv.Written, inv.Open = true, 0
		out.WriteOff(entry, inv)
	}
	return "ok"
}

func issue(out Books, d State, e trade.Entry) string {
	offer, found := d.Offers[e.Key]
	if !found {
		return "missing"
	}
	if offer.Status != "quoted" {
		return "conflict"
	}
	if d.Day > offer.Until {
		return "expired"
	}
	terms := d.Terms[offer.Customer]
	if terms.Frozen || !d.Customers[offer.Customer] {
		return "inactive"
	}
	if d.Orders[offer.Order].Status != "shipped" {
		return "conflict"
	}
	open, overdue := exposure(d, offer.Customer)
	if overdue {
		return "overdue"
	}
	gross := offer.Net + offer.Tax
	if gross > terms.Limit-open {
		return "capacity"
	}
	offer.Status = "billed"
	inv := trade.Invoice{Customer: offer.Customer, Open: gross, Due: d.Day + terms.Days}
	e.Debtors = converted(gross, offer.Rate)
	e.Tax = -converted(offer.Tax, offer.Rate)
	e.Income = -e.Debtors - e.Tax
	out.Issue(e, offer, inv)
	return "ok"
}

func matchReceipt(out Books, w trade.Input, d State, e trade.Entry) string {
	if w.Key == "" {
		return "invalid"
	}
	if _, used := d.Allocations[w.Key]; used {
		return "duplicate"
	}
	inv, billed := d.Invoices[w.Ref]
	receipt, received := d.Receipts[w.From]
	if !billed || !received {
		return "missing"
	}
	if inv.Customer != receipt.Customer {
		return "mismatch"
	}
	if inv.Disputed {
		return "conflict"
	}
	if w.Amount < 1 || w.Amount > inv.Open || w.Amount > receipt.Free {
		return "capacity"
	}
	// Round outstanding balances, preserving the final cent on partial matches.
	rate := d.Offers[w.Ref].Rate
	a := trade.Allocation{
		Invoice: w.Ref, Receipt: w.From, Amount: w.Amount,
		Debt: converted(inv.Open, rate) - converted(inv.Open-w.Amount, rate),
		Cash: converted(receipt.Free, receipt.Rate) - converted(receipt.Free-w.Amount, receipt.Rate),
	}
	inv.Open -= a.Amount
	receipt.Free -= a.Amount
	e.Debtors, e.Holding, e.FX = -a.Debt, a.Cash, a.Debt-a.Cash
	out.Allocate(e, a, inv, receipt)
	return "ok"
}

func reverseMatch(out Books, d State, e trade.Entry) string {
	a, found := d.Allocations[e.Key]
	if !found {
		return "missing"
	}
	inv := d.Invoices[a.Invoice]
	if a.Reversed || inv.Written {
		return "conflict"
	}
	// A later match can change either rounding residual. Ignore undone matches.
	for i := len(d.Journal) - 1; i >= 0; i-- {
		row := d.Journal[i]
		if row.Action != "match" {
			continue
		}
		if row.Key == e.Key {
			break
		}
		later := d.Allocations[row.Key]
		if !later.Reversed && (later.Invoice == a.Invoice || later.Receipt == a.Receipt) {
			return "sequence"
		}
	}
	receipt := d.Receipts[a.Receipt]
	inv.Open += a.Amount
	receipt.Free += a.Amount
	a.Reversed = true
	e.Debtors, e.Holding, e.FX = a.Debt, -a.Cash, a.Cash-a.Debt
	out.Allocate(e, a, inv, receipt)
	return "ok"
}
