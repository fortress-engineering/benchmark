package host

import (
	"network/application"
	"network/depot"
	"network/wire"
)

func serviceView(d *depot.Depot, c wire.Command) wire.Result {
	id := c.ID
	switch c.Op {
	case "device":
		if v := d.Devices[id]; v != nil {
			return row(id, v.Order, v.Policy, v.Owner, v.Start, v.Expiry, v.Status, v.Claims, v.Remaining, v.OpenTicket)
		}
	case "bulletin":
		if r := d.Recalls[id]; r != nil {
			return row(id, r.SKU, r.Site, r.End, r.Status, len(r.Applied))
		}
	case "estimate":
		e, s := d.Estimate(id)
		if s != application.OK {
			return reply(s)
		}
		return row(id, e.Total, e.Benefit, e.Due())
	case "case":
		if t := d.Tickets[id]; t != nil {
			covered := 0
			if t.Covered {
				covered = 1
			}
			fields := []any{t.Device, t.Owner, t.Site, t.Opened, t.Recall, covered, t.Status}
			if c.Version != 1 {
				fields = append(fields, t.Technician, t.Visit, t.ClosedDay)
			}
			return row(id, fields...)
		}
	case "capacity":
		if s := d.Shifts[id]; s != nil {
			return row(id, s.Site, s.Day, s.Technician, s.Capacity, s.Remaining)
		}
	case "component":
		if p := d.Parts[id]; p != nil {
			return row(id, p.Ticket, p.SKU, p.Units, p.Price, p.Status)
		}
	case "invoice":
		i, s := d.Invoice(id)
		if s != application.OK {
			return reply(s)
		}
		return row(id, i.Total, i.Benefit, i.Paid, i.Balance, i.Recovered, i.WrittenOff)
	case "claim":
		if v := d.Claims[id]; v != nil {
			return row(id, v.Ticket, v.Benefit, v.Approved, v.Status, v.Filer, v.Assessor)
		}
	case "report":
		if r, ok := d.Reports[id]; ok {
			fields := []any{r.Day, r.Count, r.Charges, r.Benefit, r.Paid, r.Outstanding}
			if c.Version != 1 {
				fields = append(fields, r.Unsettled, r.Recovered, r.WrittenOff)
			}
			return row(id, fields...)
		}
	}
	return reply(application.Missing)
}
