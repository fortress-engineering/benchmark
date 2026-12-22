package subscription

import "network/application"

type Invoice struct {
	Contract, Owner string
	Period
	Price
	Due, Paid, Credit int
	Status, Dispute   string
	Exported          bool
}

func (i *Invoice) Balance() int { return i.Total - i.Paid - i.Credit }

func (r *Register) Bill(id, contract string) application.Status {
	if r.Invoices[id] != nil {
		return application.Duplicate
	}
	c := r.Contracts[contract]
	if c == nil {
		return application.Missing
	}
	if c.Status != "active" {
		return application.Conflict
	}
	if r.Today <= c.End {
		return "early"
	}
	price, status := r.Estimate(contract)
	if status != application.OK {
		return status
	}
	// No further readings can reach this period. Renewal creates a fresh daily meter.
	r.Invoices[id] = &Invoice{Contract: contract, Owner: c.Owner, Period: c.Period,
		Price: price, Due: r.Today + 7, Status: "open"}
	c.LastInvoice = id
	c.Status = "paused"
	if c.Stop {
		c.Status = "ended"
	}
	return application.OK
}

type Earnings struct {
	Flat, Variable, Tax, Credit int
}

func (e Earnings) Net() int { return e.Flat + e.Variable - e.Credit }

func (r *Register) Earned(id string, day int) (Earnings, application.Status) {
	i := r.Invoices[id]
	if i == nil {
		return Earnings{}, application.Missing
	}
	if day < 1 || day > r.Today {
		return Earnings{}, application.Invalid
	}
	if day < i.Start {
		return Earnings{}, application.OK
	}
	if day >= i.End {
		return Earnings{Flat: i.Flat, Variable: i.Variable, Tax: i.Tax, Credit: i.Credit}, application.OK
	}
	units := 0
	for date, usage := range i.Daily {
		if date <= day {
			units += usage
		}
	}
	// A billed plan's bands are immutable, including after withdrawal.
	price, status := r.Price(i.Plan, units)
	flat := i.Flat * (day - i.Start + 1) / (i.End - i.Start + 1)
	return Earnings{Flat: flat, Variable: price.Variable}, status
}
