package receivables

type Agreement struct {
	Currency             string
	Limit, Days, TaxRate int
	Frozen               bool
}

func (b *Book) exposure(customer string, today int) (outstanding int, overdue bool) {
	for _, invoice := range b.records.Invoices {
		if invoice.Customer == customer && invoice.Open > 0 {
			outstanding += invoice.Open
			overdue = overdue || invoice.Due < today
		}
	}
	return
}

func (b *Book) Agree(customer, currency string, limit, days, tax int) string {
	if currency != "USD" && currency != "EUR" && currency != "GBP" {
		return "invalid"
	}
	if limit < 1 || limit > 1_000_000_000 || days < 1 || days > 90 || tax < 0 || tax > 2500 {
		return "invalid"
	}
	current, exists := b.records.Terms[customer]
	if exists && current.Currency != currency {
		return "conflict"
	}
	if balance, _ := b.exposure(customer, 0); limit < balance {
		return "capacity"
	}
	b.records.Terms[customer] = Agreement{currency, limit, days, tax, current.Frozen}
	return "ok"
}

func (b *Book) Suspend(customer string, frozen bool) string {
	terms, exists := b.records.Terms[customer]
	if !exists {
		return "missing"
	}
	if terms.Frozen == frozen {
		return "conflict"
	}
	terms.Frozen = frozen
	b.records.Terms[customer] = terms
	return "ok"
}

func (b *Book) PublishRate(currency string, rate int) string {
	if (currency != "EUR" && currency != "GBP") || rate < 1 || rate > 1000 {
		return "invalid"
	}
	b.records.Rates[currency] = rate
	return "ok"
}

func (b *Book) rate(currency string) int {
	if currency == "USD" {
		return 100
	}
	return b.records.Rates[currency]
}

// All source amounts are nonnegative and rates are bounded at entry.
func convert(amount, rate int) int       { return (amount*rate + 50) / 100 }
func basisPoints(amount, points int) int { return (amount*points + 5000) / 10000 }

type Quote struct {
	Customer, Order, Status string
	Net, Tax, Until, Rate   int
}

func (b *Book) Offer(customer, order, key string, amount, discount, until, today int, shipment func(string, string) string) string {
	terms, exists := b.records.Terms[customer]
	if !exists {
		return "missing"
	}
	if code := shipment(order, customer); code != "ok" {
		return code
	}
	if key == "" {
		return "invalid"
	}
	if _, exists := b.records.Offers[key]; exists {
		return "duplicate"
	}
	if amount < 1 || amount > 1_000_000 || until < today || until > 365000 || discount < 0 || discount > 5000 {
		return "invalid"
	}
	rate := b.rate(terms.Currency)
	if rate == 0 {
		return "missing"
	}
	net := amount - basisPoints(amount, discount)
	b.records.Offers[key] = Quote{
		Customer: customer, Order: order, Status: "quoted",
		Net: net, Tax: basisPoints(net, terms.TaxRate), Until: until, Rate: rate,
	}
	return "ok"
}

func (b *Book) Revoke(key string) string {
	q, exists := b.records.Offers[key]
	if !exists {
		return "missing"
	}
	if q.Status != "quoted" {
		return "conflict"
	}
	q.Status = "revoked"
	b.records.Offers[key] = q
	return "ok"
}
