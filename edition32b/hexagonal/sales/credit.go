package sales

import "network/application"

type Buyer struct {
	Currency, Status                   string
	Limit, Terms, Exposure, RealizedFX int
}

func validLimit(n int) bool { return n > 0 && n <= 1_000_000_000_000 }

func (o *Office) Customer(id, currency string, limit, terms int) application.Status {
	if o.Buyers[id] != nil {
		return application.Duplicate
	}
	if !validLimit(limit) || terms < 1 || terms > 90 {
		return application.Invalid
	}
	o.Buyers[id] = &Buyer{Currency: currency, Limit: limit, Terms: terms, Status: "active"}
	return application.OK
}

func (o *Office) Block(id string) application.Status {
	return o.changeStatus(id, "active", "blocked")
}

func (o *Office) Release(id string) application.Status {
	return o.changeStatus(id, "blocked", "active")
}

func (o *Office) changeStatus(id, from, to string) application.Status {
	b := o.Buyers[id]
	if b == nil {
		return application.Missing
	}
	if b.Status != from {
		return application.Conflict
	}
	b.Status = to
	return application.OK
}

func (o *Office) Limit(id string, n int) application.Status {
	b := o.Buyers[id]
	if b == nil {
		return application.Missing
	}
	if !validLimit(n) {
		return application.Invalid
	}
	if n < b.Exposure {
		return "exposure"
	}
	b.Limit = n
	return application.OK
}
