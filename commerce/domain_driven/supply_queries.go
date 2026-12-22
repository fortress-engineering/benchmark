package main

import (
	"network/decision"
	"network/wire"
)

func (o office) read(c wire.Command) (wire.Result, bool) {
	s, r, id := o.Desk, o.Receipts, c.ID
	switch c.Op {
	case "partner":
		if v := s.Vendors[id]; v != nil {
			return row(id, "%s:%s:%d:%d:%d:%d", v.Kind, v.Status, v.Limit, v.Days, v.Exposure, o.Bills.Aging(o.Today)[id].Arrears()), true
		}
	case "agreement":
		if a := s.Agreements[id]; a != nil {
			return row(id, "%s:%s:%d:%d:%d:%d:%s", a.Vendor, a.SKU, a.Price, a.Lot, a.Rate, a.Expiry, a.Status), true
		}
	case "forecast":
		if p := s.Plans[id]; p != nil {
			return row(id, "%s:%s:%d:%d:%d:%d:%d", p.Site, p.SKU, p.Safety, p.Target, p.Free, p.Recommended, p.Observed), true
		}
	case "rank":
		q, d := s.Rank(id, o.Today, o.delinquencies())
		if d != decision.OK {
			return answer(d), true
		}
		return row(id, "%s:%s:%d:%d:%d", q.ID, q.Vendor, q.Gross, q.Tax, q.Arrival), true
	case "tender":
		if t := s.Tenders[id]; t != nil {
			return row(id, "%s:%d:%d:%s:%s:%s", t.Plan, t.Units, t.Deadline, t.Actor, t.Status, optional(t.Winner)), true
		}
	case "purchase":
		if p := r.Purchases[id]; p != nil {
			return row(id, "%s:%s:%d:%d:%d:%d:%s:%d:%d:%d:%d", p.Vendor, p.Quote, p.Units, p.Gross, p.Tax, p.Arrival, p.Status, p.Planned, p.Received, p.Invoiced, p.Paid), true
		}
	case "inbound":
		if l := r.Loads[id]; l != nil {
			return row(id, "%s:%s:%d:%d:%d:%s:%d:%d:%s:%s", l.Purchase, l.Appointment, l.Units, l.Gross, l.Tax, l.Status, l.Arrived, l.Late, optional(l.Clerk), optional(l.Checker)), true
		}
	case "window":
		if w := r.Windows[id]; w != nil {
			return row(id, "%s:%d:%d:%d", w.Site, w.Day, w.Capacity, w.Remaining), true
		}
	case "quality":
		if s.Vendors[id] != nil {
			q := r.Quality(id)
			return row(id, "%d:%d:%d:%d", q.Stocked, q.Late, q.LateUnitDays, q.Outstanding), true
		}
	case "bill":
		if b := o.Bills[id]; b != nil {
			return row(id, "%s:%d:%d:%d:%s:%s:%s:%s:%d", b.Consignment, b.Submitted.Gross, b.Submitted.Tax, b.Due, b.Status, b.Submitter, optional(b.Resolver), optional(b.Approver), b.PaidDay), true
		}
	case "aging":
		if s.Vendors[id] != nil {
			a := o.Bills.Aging(o.Today)[id]
			return row(id, "%d:%d:%d:%d:%d", a.Current, a.FirstMonth, a.SecondMonth, a.Older, a.Disputed), true
		}
	default:
		return wire.Result{}, false
	}
	return answer(decision.Missing), true
}
