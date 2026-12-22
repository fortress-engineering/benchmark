package supply

import "network/application"

type Invoice struct {
	Consignment, Status           string
	Submitter, Resolver, Approver string
	Submitted                     Amounts
	Due, PaidDay                  int
}

func (o *Office) Invoice(id, consignment string, submitted Amounts, actor string) application.Status {
	if o.Invoices[id] != nil {
		return application.Duplicate
	}
	c := o.Consignments[consignment]
	if c == nil {
		return application.Missing
	}
	if c.Status != "stocked" {
		return application.Conflict
	}
	if c.Invoice != "" {
		return application.Duplicate
	}
	if submitted.Gross <= 0 || submitted.Tax < 0 || submitted.Tax > submitted.Gross {
		return application.Invalid
	}
	p := o.Purchases[c.Purchase]
	b := &Invoice{Consignment: consignment, Status: "pending", Submitter: actor, Submitted: submitted, Due: o.Today + p.Days}
	if submitted != c.Amounts {
		b.Status = "disputed"
	}
	c.Invoice = id
	o.Invoices[id] = b
	p.Invoiced += c.Units
	return application.OK
}

func (o *Office) Resolve(id string, corrected Amounts, actor string) application.Status {
	b := o.Invoices[id]
	if b == nil {
		return application.Missing
	}
	if b.Status != "disputed" {
		return application.Conflict
	}
	if actor == b.Submitter {
		return application.Forbidden
	}
	if corrected != o.Consignments[b.Consignment].Amounts {
		return "mismatch"
	}
	b.Resolver, b.Status = actor, "pending"
	return application.OK
}

func (o *Office) Approve(id, actor string) application.Status {
	b := o.Invoices[id]
	if b == nil {
		return application.Missing
	}
	if b.Status != "pending" {
		return application.Conflict
	}
	c := o.Consignments[b.Consignment]
	if actor == b.Submitter || actor == b.Resolver || actor == c.Clerk || actor == o.Purchases[c.Purchase].Awarder {
		return application.Forbidden
	}
	b.Approver, b.Status = actor, "approved"
	return application.OK
}
