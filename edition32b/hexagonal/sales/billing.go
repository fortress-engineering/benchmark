package sales

import "network/application"

type Invoice struct {
	Sale, Buyer, Issuer, Status                       string
	Gross, Base, Due, PaidForeign, PaidBase, CashBase int
}

func (i *Invoice) outstanding() int { return i.Base - i.PaidBase }

func (o *Office) Bill(id, sale, actor string) application.Status {
	if o.Invoices[id] != nil {
		return application.Duplicate
	}
	s := o.Sales[sale]
	if s == nil {
		return application.Missing
	}
	if s.Status != "exported" {
		return application.Conflict
	}
	if s.Invoice != "" {
		return application.Duplicate
	}
	if actor == s.Actor || actor == s.Picker {
		return application.Forbidden
	}
	f := o.Offers[s.Offer]
	o.Invoices[id] = &Invoice{Sale: sale, Buyer: f.Buyer, Issuer: actor, Status: "open", Gross: f.Gross, Base: f.Base, Due: o.Today + o.Buyers[f.Buyer].Terms}
	s.Invoice = id
	return application.OK
}
