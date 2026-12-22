package domain

type Quote struct {
	ID, Tender, Agreement, Vendor string
	Price, Gross, Tax, Arrival    int
}

func (t Tender) PriceBid(q *Quote, sku string, a Agreement, s Supplier, today int) Fault {
	if a.SKU != sku {
		return "mismatch"
	}
	if !a.Current(today) {
		return "expired"
	}
	if s.Status != "active" {
		return "suspended"
	}
	if today > t.Deadline {
		return "late"
	}
	if t.Units%a.Lot != 0 || q.Price < 1 || q.Price > a.Price || q.Arrival <= t.Deadline {
		return Invalid
	}
	net := q.Price * t.Units
	q.Vendor = a.Supplier
	q.Tax = (net*a.Rate + 5000) / 10000
	q.Gross = net + q.Tax
	return ""
}

func (q Quote) PreferredTo(other *Quote) bool {
	if other == nil || q.Gross != other.Gross {
		return other == nil || q.Gross < other.Gross
	}
	if q.Arrival != other.Arrival {
		return q.Arrival < other.Arrival
	}
	return q.ID < other.ID
}

func (t Tender) CanAward(actor string, today int) Fault {
	if t.Status != "bidding" {
		return Conflict
	}
	if today <= t.Deadline {
		return "early"
	}
	if t.Actor == actor {
		return Forbidden
	}
	return ""
}
