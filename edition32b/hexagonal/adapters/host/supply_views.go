package host

import (
	"network/application"
	"network/supply"
	"network/wire"
)

func supplyView(o *supply.Office, op, id string) wire.Result {
	switch op {
	case "partner":
		if v := o.Vendors[id]; v != nil {
			return row(id, v.Kind, v.Status, v.Limit, v.Days, v.Exposure, o.Aging(id).Arrears())
		}
	case "agreement":
		if a := o.Agreements[id]; a != nil {
			return row(id, a.Supplier, a.SKU, a.Price, a.Lot, a.Rate, a.Expiry, a.Status)
		}
	case "forecast":
		if p := o.Plans[id]; p != nil {
			return row(id, p.Site, p.SKU, p.Safety, p.Target, p.Free, p.Recommended, p.Observed)
		}
	case "rank":
		q, status := o.Rank(id)
		if status != application.OK {
			return reply(status)
		}
		return row(id, q.ID, q.Vendor, q.Gross, q.Tax, q.Arrival)
	case "tender":
		if t := o.Tenders[id]; t != nil {
			return row(id, t.Plan, t.Units, t.Deadline, t.Actor, t.Status, t.WinningQuote)
		}
	case "purchase":
		if p := o.Purchases[id]; p != nil {
			return row(id, p.Vendor, p.Quote, p.Units, p.Gross, p.Tax, p.Arrival, p.Status, p.Planned, p.Received, p.Invoiced, p.Paid)
		}
	case "inbound":
		if c := o.Consignments[id]; c != nil {
			return row(id, c.Purchase, c.Appointment, c.Units, c.Gross, c.Tax, c.Status, c.Arrived, c.Late, c.Clerk, c.Checker)
		}
	case "window":
		if a := o.Appointments[id]; a != nil {
			return row(id, a.Site, a.Day, a.Capacity, a.Remaining)
		}
	case "quality":
		if o.Vendors[id] != nil {
			q := o.Quality(id)
			return row(id, q.Stocked, q.Late, q.LateUnitDays, q.Outstanding)
		}
	case "bill":
		if b := o.Invoices[id]; b != nil {
			return row(id, b.Consignment, b.Submitted.Gross, b.Submitted.Tax, b.Due, b.Status, b.Submitter, b.Resolver, b.Approver, b.PaidDay)
		}
	case "aging":
		if o.Vendors[id] != nil {
			a := o.Aging(id)
			return row(id, a.Current, a.Days1to30, a.Days31to60, a.Older, a.Disputed)
		}
	}
	return reply(application.Missing)
}
