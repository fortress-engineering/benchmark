package supply

import "network/application"

type Quote struct {
	ID, Agreement, Vendor string
	Price, Arrival        int
	Amounts
}

func (o *Office) Bid(id, tender, agreement string, price, arrival int) application.Status {
	if o.Quotes[id] != nil {
		return application.Duplicate
	}
	t, status := o.bidding(tender)
	if status != application.OK {
		return status
	}
	a := o.Agreements[agreement]
	if a == nil {
		return application.Missing
	}
	if a.SKU != o.Plans[t.Plan].SKU {
		return "mismatch"
	}
	if !a.validOn(o.Today) {
		return "expired"
	}
	if o.Vendors[a.Supplier].Status != "active" {
		return "suspended"
	}
	if o.Today > t.Deadline {
		return "late"
	}
	if t.Units%a.Lot != 0 || price < 1 || price > a.Price || arrival <= t.Deadline {
		return application.Invalid
	}
	if _, ok := t.Bids[a.Supplier]; ok {
		return application.Duplicate
	}
	t.Bids[a.Supplier] = id
	o.Quotes[id] = &Quote{ID: id, Agreement: agreement, Vendor: a.Supplier, Price: price, Arrival: arrival, Amounts: priceLot(price, t.Units, a.Rate)}
	return application.OK
}

func (q *Quote) betterThan(other *Quote) bool {
	if other == nil || q.Gross != other.Gross {
		return other == nil || q.Gross < other.Gross
	}
	if q.Arrival != other.Arrival {
		return q.Arrival < other.Arrival
	}
	return q.ID < other.ID
}

func (o *Office) Rank(id string) (*Quote, application.Status) {
	t, status := o.bidding(id)
	if status != application.OK {
		return nil, status
	}
	return o.best(t)
}

// Recheck eligibility on award even if the tender was previously ranked.
func (o *Office) best(t *Tender) (*Quote, application.Status) {
	overdue := o.overdueVendors()
	var best *Quote
	for vendor, id := range t.Bids {
		v, q := o.Vendors[vendor], o.Quotes[id]
		if v.Status != "active" || !o.Agreements[q.Agreement].validOn(o.Today) || overdue[vendor] || q.Gross > v.Limit-v.Exposure {
			continue
		}
		if q.betterThan(best) {
			best = q
		}
	}
	if best == nil {
		return nil, "empty"
	}
	return best, application.OK
}
