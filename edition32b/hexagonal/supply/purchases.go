package supply

import "network/application"

type Purchase struct {
	Vendor, Quote, Awarder, Site, SKU, Status string
	Days, Price, Arrival                      int
	Amounts
	Units, Planned, Received, Invoiced, Paid int
}

func (o *Office) Award(id, tender, actor string) application.Status {
	if o.Purchases[id] != nil {
		return application.Duplicate
	}
	t, status := o.bidding(tender)
	if status != application.OK {
		return status
	}
	if o.Today <= t.Deadline {
		return "early"
	}
	if t.Actor == actor {
		return application.Forbidden
	}
	q, status := o.best(t)
	if status != application.OK {
		return status
	}
	v, p := o.Vendors[q.Vendor], o.Plans[t.Plan]
	o.Purchases[id] = &Purchase{
		Vendor: q.Vendor, Quote: q.ID, Awarder: actor, Site: p.Site, SKU: p.SKU, Status: "ordered",
		Days: v.Days, Price: q.Price, Arrival: q.Arrival, Amounts: q.Amounts, Units: t.Units,
	}
	t.Status, t.WinningQuote = "awarded", q.ID
	v.Exposure += q.Gross
	return application.OK
}

func (o *Office) Terminate(id, actor string) application.Status {
	p := o.Purchases[id]
	if p == nil {
		return application.Missing
	}
	if p.Status != "ordered" || p.Planned != 0 {
		return application.Conflict
	}
	if actor != p.Awarder {
		return application.Forbidden
	}
	p.Status = "terminated"
	o.Vendors[p.Vendor].Exposure -= p.Gross
	return application.OK
}
