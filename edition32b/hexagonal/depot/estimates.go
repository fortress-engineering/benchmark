package depot

import "network/application"

type Part struct {
	Ticket, SKU, Status    string
	Units, Price, Extended int
}

func (d *Depot) Part(id, ticket, sku string, units, price int) application.Status {
	if d.Parts[id] != nil {
		return application.Duplicate
	}
	t := d.Tickets[ticket]
	if s := t.require("estimated"); s != application.OK {
		return s
	}
	if units < 1 || units > 10000 || price < 1 || price > 100000 {
		return application.Invalid
	}
	if len(t.Parts) >= 20 {
		return "limit"
	}
	d.Parts[id] = &Part{Ticket: ticket, SKU: sku, Status: "quoted", Units: units, Price: price, Extended: units * price}
	t.Parts = append(t.Parts, id)
	return application.OK
}

func (d *Depot) Remove(id string) application.Status {
	p := d.Parts[id]
	if p == nil {
		return application.Missing
	}
	if p.Status != "quoted" || d.Tickets[p.Ticket].Status != "estimated" {
		return application.Conflict
	}
	p.Status = "withdrawn"
	return application.OK
}

type Estimate struct{ Total, Benefit int }

func (e Estimate) Due() int { return e.Total - e.Benefit }

func (d *Depot) Estimate(id string) (Estimate, application.Status) {
	t := d.Tickets[id]
	if t == nil {
		return Estimate{}, application.Missing
	}
	if t.Agreed != nil {
		return *t.Agreed, application.OK
	}
	if t.Status != "estimated" {
		return Estimate{}, application.Conflict
	}
	e := Estimate{Total: t.Labor}
	for _, line := range t.Parts {
		p := d.Parts[line]
		if p.Status != "withdrawn" {
			e.Total += p.Extended
		}
	}
	if t.Recall != "" {
		e.Benefit = e.Total
	} else if t.Covered {
		v := d.Devices[t.Device]
		e.Benefit = min(v.Remaining, max(0, e.Total-d.Policies[v.Policy].Deductible))
	}
	return e, application.OK
}

func (d *Depot) Consent(id, actor string, amount int) application.Status {
	t := d.Tickets[id]
	if s := t.require("estimated"); s != application.OK {
		return s
	}
	if actor != t.Owner {
		return application.Forbidden
	}
	e, _ := d.Estimate(id)
	if amount != e.Due() {
		return "mismatch"
	}
	t.Agreed, t.Status = &e, "accepted"
	return application.OK
}
