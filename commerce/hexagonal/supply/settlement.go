package supply

import "network/application"

func (o *Office) Remit(id string, treasury Treasury) application.Status {
	b := o.Invoices[id]
	if b == nil {
		return application.Missing
	}
	if b.Status == "sent" || b.Status == "paid" {
		return application.OK
	}
	if b.Status != "approved" {
		return application.Conflict
	}
	c := o.Consignments[b.Consignment]
	status := treasury.Payout(id, c.Gross, b.Approver)
	if status != application.OK && status != application.Duplicate {
		return status
	}
	b.Status = "sent"
	return application.OK
}

func (o *Office) Clear(id string, treasury Treasury) application.Status {
	b := o.Invoices[id]
	if b == nil {
		return application.Missing
	}
	if b.Status == "paid" {
		return application.OK
	}
	if b.Status != "sent" {
		return application.Conflict
	}
	payment, status := treasury.Payment(id)
	if status != application.OK {
		return status
	}
	if payment.Status != "settled" {
		return application.Waiting
	}
	c := o.Consignments[b.Consignment]
	if payment.Kind != "payout" || payment.Gross != c.Gross || payment.Originator != b.Approver {
		return application.Disputed
	}
	b.Status, b.PaidDay = "paid", o.Today
	p := o.Purchases[c.Purchase]
	p.Paid += c.Units
	if p.Paid == p.Units {
		p.Status = "complete"
		o.Vendors[p.Vendor].Exposure -= p.Gross
	}
	return application.OK
}
