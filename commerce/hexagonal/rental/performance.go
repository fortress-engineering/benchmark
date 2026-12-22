package rental

import "network/application"

type Performance struct {
	Billed, Collected, Transferred, ServiceCost, Depreciation int
}

func (p Performance) Net() int { return p.Billed - p.ServiceCost - p.Depreciation }

func (r *Register) Performance(asset string) (Performance, application.Status) {
	value, s := r.Value(asset, r.Today)
	if s != application.OK {
		return Performance{}, s
	}
	p := Performance{Depreciation: value.Accumulated}
	for _, b := range r.Bookings {
		if b.Asset != asset || b.Invoice == nil {
			continue
		}
		i := b.Invoice
		p.Billed += i.Total()
		p.Collected += i.Applied + i.Paid
		if i.Transferred {
			p.Transferred += i.Total()
		}
	}
	for _, j := range r.Jobs {
		if j.Asset == asset && (j.Status == "certified" || j.Status == "failed") {
			p.ServiceCost += j.Amount
		}
	}
	return p, application.OK
}
