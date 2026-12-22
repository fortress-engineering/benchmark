package receivables

type Receipt struct {
	Customer           string
	Free, Rate, Amount int
}

type Allocation struct {
	Invoice, Receipt   string
	Amount, Debt, Cash int
	Reversed           bool
}

func (b *Book) Deposit(customer, key string, amount, today int) string {
	if today < b.records.ClosedThrough {
		return "closed"
	}
	terms, exists := b.records.Terms[customer]
	if !exists {
		return "missing"
	}
	if key == "" {
		return "invalid"
	}
	if _, taken := b.records.Receipts[key]; taken {
		return "duplicate"
	}
	if amount < 1 || amount > 10_000_000 {
		return "invalid"
	}
	rate := b.rate(terms.Currency)
	if rate == 0 {
		return "missing"
	}
	b.records.Receipts[key] = Receipt{customer, amount, rate, amount}
	base := convert(amount, rate)
	b.post(Posting{Action: "deposit", Key: key, Day: today, Bank: base, Holding: -base})
	return "ok"
}

// Apply rounding to balances so that successive draws telescope.
func drop(balance, amount, rate int) int {
	return convert(balance, rate) - convert(balance-amount, rate)
}

func (b *Book) Match(key, invoice, receipt string, amount, today int) string {
	if today < b.records.ClosedThrough {
		return "closed"
	}
	if key == "" {
		return "invalid"
	}
	if _, used := b.records.Allocations[key]; used {
		return "duplicate"
	}
	v, foundInvoice := b.records.Invoices[invoice]
	r, foundReceipt := b.records.Receipts[receipt]
	if !foundInvoice || !foundReceipt {
		return "missing"
	}
	if v.Customer != r.Customer {
		return "mismatch"
	}
	if v.Disputed {
		return "conflict"
	}
	if amount < 1 || amount > v.Open || amount > r.Free {
		return "capacity"
	}
	debt := drop(v.Open, amount, b.records.Offers[invoice].Rate)
	cash := drop(r.Free, amount, r.Rate)
	v.Open -= amount
	r.Free -= amount
	b.records.Invoices[invoice], b.records.Receipts[receipt] = v, r
	b.records.Allocations[key] = Allocation{invoice, receipt, amount, debt, cash, false}
	b.post(Posting{Action: "match", Key: key, Day: today, Debtors: -debt, Holding: cash, FX: debt - cash})
	return "ok"
}

func (b *Book) Unmatch(key string, today int) string {
	if today < b.records.ClosedThrough {
		return "closed"
	}
	a, exists := b.records.Allocations[key]
	if !exists {
		return "missing"
	}
	v := b.records.Invoices[a.Invoice]
	if a.Reversed || v.Written {
		return "conflict"
	}
	// Both documents must be at their original post-match balances.
	for i := len(b.records.Journal) - 1; i >= 0; i-- {
		p := b.records.Journal[i]
		if p.Action != "match" {
			continue
		}
		if p.Key == key {
			break
		}
		later := b.records.Allocations[p.Key]
		if !later.Reversed && (later.Invoice == a.Invoice || later.Receipt == a.Receipt) {
			return "sequence"
		}
	}
	r := b.records.Receipts[a.Receipt]
	v.Open += a.Amount
	r.Free += a.Amount
	a.Reversed = true
	b.records.Invoices[a.Invoice], b.records.Receipts[a.Receipt] = v, r
	b.records.Allocations[key] = a
	b.post(Posting{Action: "unmatch", Key: key, Day: today, Debtors: a.Debt, Holding: -a.Cash, FX: a.Cash - a.Debt})
	return "ok"
}
