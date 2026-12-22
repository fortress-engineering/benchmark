package supply

import "network/application"

type Consignment struct {
	Purchase, Appointment, Status, Clerk, Checker, Invoice string
	Units, Arrived, Late                                   int
	Amounts
}

func (o *Office) Arrive(id, actor string) application.Status {
	c := o.Consignments[id]
	if c == nil {
		return application.Missing
	}
	if c.Status != "scheduled" {
		return application.Conflict
	}
	if o.Today < o.Appointments[c.Appointment].Day {
		return "early"
	}
	p := o.Purchases[c.Purchase]
	if actor == p.Awarder {
		return application.Forbidden
	}
	c.Arrived, c.Late = o.Today, max(0, o.Today-p.Arrival)
	c.Status, c.Clerk = "received", actor
	return application.OK
}

func (o *Office) Accept(id, actor string) application.Status {
	c := o.Consignments[id]
	if c == nil {
		return application.Missing
	}
	if c.Status != "received" {
		return application.Conflict
	}
	if actor == c.Clerk {
		return application.Forbidden
	}
	c.Status, c.Checker = "cleared", actor
	return application.OK
}

func (o *Office) Putaway(id string, depot Receiving) application.Status {
	c := o.Consignments[id]
	if c == nil {
		return application.Missing
	}
	if c.Status == "stocked" {
		return application.OK
	}
	if c.Status != "cleared" {
		return application.Conflict
	}
	p := o.Purchases[c.Purchase]
	status := depot.Receive(id, p.Site, p.SKU, c.Units)
	if status != application.OK && status != application.Duplicate {
		return status
	}
	c.Status = "stocked"
	p.Received += c.Units
	if p.Received == p.Units {
		p.Status = "delivered"
	}
	return application.OK
}
