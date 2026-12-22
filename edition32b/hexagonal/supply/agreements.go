package supply

import "network/application"

type Agreement struct {
	Supplier, SKU            string
	Price, Lot, Rate, Expiry int
	Status                   string
}

func (a Agreement) validOn(day int) bool {
	return a.Status == "active" && a.Expiry >= day
}

func (o *Office) Terms(id string, a Agreement) application.Status {
	if o.Agreements[id] != nil {
		return application.Duplicate
	}
	v := o.Vendors[a.Supplier]
	if v == nil {
		return application.Missing
	}
	if v.Status != "active" {
		return "suspended"
	}
	if a.Price < 1 || a.Price > 100000 || a.Lot <= 0 || a.Rate < 0 || a.Rate > 5000 || a.Expiry < o.Today {
		return application.Invalid
	}
	a.Status = "active"
	o.Agreements[id] = &a
	return application.OK
}

func (o *Office) Rescind(id string) application.Status {
	a := o.Agreements[id]
	if a == nil {
		return application.Missing
	}
	if a.Status != "active" {
		return application.Conflict
	}
	a.Status = "rescinded"
	return application.OK
}
