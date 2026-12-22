package receivables

type Invoice struct {
	Customer                 string
	Open, Due, Notices, Last int
	Disputed, Written        bool
}

func (b *Book) Bill(key string, today int, active, shipped func(string) bool) string {
	if today < b.records.ClosedThrough {
		return "closed"
	}
	q, exists := b.records.Offers[key]
	if !exists {
		return "missing"
	}
	if q.Status != "quoted" {
		return "conflict"
	}
	if today > q.Until {
		return "expired"
	}
	terms := b.records.Terms[q.Customer]
	if !active(q.Customer) || terms.Frozen {
		return "inactive"
	}
	if !shipped(q.Order) {
		return "conflict"
	}
	outstanding, overdue := b.exposure(q.Customer, today)
	if overdue {
		return "overdue"
	}
	gross := q.Net + q.Tax
	if outstanding+gross > terms.Limit {
		return "capacity"
	}
	q.Status = "billed"
	b.records.Offers[key] = q
	b.records.Invoices[key] = Invoice{Customer: q.Customer, Open: gross, Due: today + terms.Days}
	debt, tax := convert(gross, q.Rate), convert(q.Tax, q.Rate)
	b.post(Posting{Action: "bill", Key: key, Day: today, Debtors: debt, Tax: -tax, Income: tax - debt})
	return "ok"
}

func (b *Book) Dispute(key string, disputed bool) string {
	v, exists := b.records.Invoices[key]
	if !exists {
		return "missing"
	}
	if v.Open == 0 || v.Disputed == disputed {
		return "conflict"
	}
	v.Disputed = disputed
	b.records.Invoices[key] = v
	return "ok"
}

func (b *Book) Remind(key string, today int) string {
	v, exists := b.records.Invoices[key]
	if !exists {
		return "missing"
	}
	if v.Open == 0 || v.Disputed {
		return "conflict"
	}
	if today <= v.Due {
		return "early"
	}
	if v.Last == today {
		return "duplicate"
	}
	v.Last = today
	v.Notices++
	b.records.Invoices[key] = v
	return "ok"
}

func (b *Book) WriteOff(key, role, actor string, today int) string {
	if today < b.records.ClosedThrough {
		return "closed"
	}
	v, exists := b.records.Invoices[key]
	if !exists {
		return "missing"
	}
	if v.Open == 0 || v.Disputed || v.Notices < 2 {
		return "conflict"
	}
	if role != "manager" || actor == "" {
		return "forbidden"
	}
	loss := convert(v.Open, b.records.Offers[key].Rate)
	v.Written, v.Open = true, 0
	b.records.Invoices[key] = v
	b.post(Posting{Action: "forgive", Key: key, Day: today, Debtors: -loss, Loss: loss})
	return "ok"
}
