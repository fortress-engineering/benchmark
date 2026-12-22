package sales

import "network/application"

type Case struct {
	Invoice, Actor, Status        string
	PromiseDay, PromisedPrincipal int
}

func (o *Office) Chase(id, invoice string, day int, actor string) application.Status {
	if o.Cases[id] != nil {
		return application.Duplicate
	}
	i := o.Invoices[invoice]
	if i == nil {
		return application.Missing
	}
	if i.Status != "open" || i.Due >= o.Today {
		return "notdue"
	}
	if day <= o.Today {
		return application.Invalid
	}
	for _, c := range o.Cases {
		if c.Invoice == invoice && c.Status == "promised" {
			return application.Duplicate
		}
	}
	o.Cases[id] = &Case{Invoice: invoice, Actor: actor, Status: "promised", PromiseDay: day, PromisedPrincipal: i.outstanding()}
	return application.OK
}

func (o *Office) Review(id string) application.Status {
	c := o.Cases[id]
	if c == nil {
		return application.Missing
	}
	if c.Status != "promised" {
		return application.Conflict
	}
	i := o.Invoices[c.Invoice]
	switch {
	case i.Status == "paid":
		c.Status = "resolved"
	case o.Today > c.PromiseDay:
		c.Status = "broken"
		o.Buyers[i.Buyer].Status = "blocked"
	default:
		return "early"
	}
	return application.OK
}
