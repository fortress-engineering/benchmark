package main

import (
	"fmt"
	"network/decision"
	"network/wire"
)

func (o depot) read(c wire.Command) (wire.Result, bool) {
	id := c.ID
	b, w, l := o.Base, o.Shop, o.Books
	t := w.Tickets[id]
	switch c.Op {
	case "device":
		if v := b.Devices[id]; v != nil {
			return row(id, "%s:%s:%s:%d:%d:%s:%d:%d:%s", v.Order, v.Policy, v.Owner, v.Start, v.Expiry, v.Status, v.Claims, v.Remaining, optional(v.Ticket)), true
		}
	case "bulletin":
		if r := b.Recalls[id]; r != nil {
			return row(id, "%s:%s:%d:%s:%d", r.SKU, r.Site, r.End, r.Status, len(r.Applied)), true
		}
	case "estimate":
		q, d := t.Estimate()
		if d != decision.OK {
			return answer(d), true
		}
		return row(id, "%d:%d:%d", q.Total, q.Benefit, q.Due()), true
	case "case":
		if t != nil {
			covered := 0
			if t.Covered {
				covered = 1
			}
			base := fmt.Sprintf("%s:%s:%s:%d:%s:%d:%s", t.Device, t.Owner, t.Site, t.Opened, optional(t.Recall), covered, t.Status)
			if c.Version == 1 {
				return row(id, "%s", base), true
			}
			return row(id, "%s:%s:%s:%d", base, optional(t.Technician), optional(t.Visit), t.Closed), true
		}
	case "capacity":
		if s := w.Shifts[id]; s != nil {
			return row(id, "%s:%d:%s:%d:%d", s.Site, s.Day, s.Technician, s.Capacity, s.Remaining), true
		}
	case "component":
		if ref, ok := w.PartTicket[id]; ok {
			p := w.Tickets[ref].Lines[id]
			return row(id, "%s:%s:%d:%d:%s", ref, p.SKU, p.Units, p.Price, p.Status), true
		}
	case "invoice":
		if i := l.Invoices[id]; i != nil {
			recovery := l.Recovery(i)
			return row(id, "%d:%d:%d:%d:%d:%d", i.Charges, i.Benefit, i.Paid, i.Balance(), recovery.Approved, recovery.WriteOff), true
		}
		if t != nil {
			return answer(decision.Conflict), true
		}
	case "claim":
		if a := l.Claims[id]; a != nil {
			return row(id, "%s:%d:%d:%s:%s:%s", a.Ticket, a.Benefit, a.Approved, a.Status, a.Filer, optional(a.Assessor)), true
		}
	case "report":
		if s, ok := l.Reports[id]; ok {
			base := fmt.Sprintf("%d:%d:%d:%d:%d:%d", s.Day, s.Count, s.Charges, s.Benefit, s.Paid, s.Outstanding)
			if c.Version == 1 {
				return row(id, "%s", base), true
			}
			return row(id, "%s:%d:%d:%d", base, s.Unsettled, s.Recovered, s.WrittenOff), true
		}
	default:
		return wire.Result{}, false
	}
	return answer(decision.Missing), true
}
