package sales

import "network/application"

type Sale struct {
	Offer, Actor, Status, Picker, Invoice string
	ShippedDay, DeliveredDay              int
}

func (o *Office) Confirm(id, offer, actor string) application.Status {
	if o.Sales[id] != nil {
		return application.Duplicate
	}
	f := o.Offers[offer]
	if f == nil {
		return application.Missing
	}
	if f.Status != "open" {
		return application.Conflict
	}
	if o.Today > f.Expiry {
		return "expired"
	}
	b := o.Buyers[f.Buyer]
	if b.Status == "blocked" {
		return "blocked"
	}
	if o.Age(f.Buyer).PastDue() > 0 {
		return "overdue"
	}
	d, p := o.Deals[f.Deal], o.Promotions[f.Promo]
	if d != nil && d.Available < f.Units {
		return "quota"
	}
	if p != nil && p.Remaining < f.Discount {
		return "budget"
	}
	if b.Exposure+f.Base > b.Limit {
		return "credit"
	}

	if d != nil {
		d.Available -= f.Units
	}
	if p != nil {
		p.Remaining -= f.Discount
	}
	b.Exposure += f.Base
	f.Status = "won"
	o.Sales[id] = &Sale{Offer: offer, Actor: actor, Status: "committed"}
	return application.OK
}

func (o *Office) releaseCommitment(f *Offer) {
	if d := o.Deals[f.Deal]; d != nil {
		d.Available += f.Units
	}
	if p := o.Promotions[f.Promo]; p != nil {
		p.Remaining += f.Discount
	}
	o.Buyers[f.Buyer].Exposure -= f.Base
}
