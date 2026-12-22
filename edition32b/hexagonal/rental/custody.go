package rental

import "network/application"

func (r *Register) Pickup(id, actor string, office CreditOffice) application.Status {
	b := r.Bookings[id]
	if b == nil {
		return application.Missing
	}
	if b.Status != "reserved" {
		return application.Conflict
	}
	if b.Renter != actor {
		return application.Forbidden
	}
	if r.Today < b.Start || r.Today > b.End {
		return "window"
	}
	a, w := r.Assets[b.Asset], r.Renters[b.Renter]
	if a.Status != "available" {
		return "busy"
	}
	if !r.inspected(a, b.End) {
		return "inspection"
	}
	if w.Owed > 0 {
		return "debt"
	}
	if s := credit(w.Buyer, office); s != application.OK {
		return s
	}
	a.Status, b.Status = "out", "out"
	b.Picked, b.StartMeter = r.Today, a.Meter
	return application.OK
}

func (r *Register) Return(id, actor string, meter int) application.Status {
	b := r.Bookings[id]
	if b == nil {
		return application.Missing
	}
	if b.Status != "out" {
		return application.Conflict
	}
	a := r.Assets[b.Asset]
	if a.Custodian != actor {
		return application.Forbidden
	}
	if meter < b.StartMeter || meter > b.StartMeter+1000000 {
		return application.Invalid
	}
	b.Returned, b.EndMeter, b.Status = r.Today, meter, "returned"
	a.Meter, a.Status = meter, "awaiting"
	return application.OK
}
