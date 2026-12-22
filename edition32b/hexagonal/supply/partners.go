package supply

import "network/application"

type Vendor struct {
	Kind, Status          string
	Limit, Days, Exposure int
}

func validCredit(limit, days int) bool {
	return limit > 0 && days >= 1 && days <= 120
}

func (o *Office) Supplier(id string, limit, days int, kind string) application.Status {
	if o.Vendors[id] != nil {
		return application.Duplicate
	}
	if !validCredit(limit, days) || (kind != "domestic" && kind != "import") {
		return application.Invalid
	}
	o.Vendors[id] = &Vendor{Kind: kind, Status: "active", Limit: limit, Days: days}
	return application.OK
}

func (o *Office) Suspend(id string) application.Status {
	return o.transitionVendor(id, "active", "suspended")
}

func (o *Office) Reinstate(id string) application.Status {
	return o.transitionVendor(id, "suspended", "active")
}

func (o *Office) transitionVendor(id, from, to string) application.Status {
	v := o.Vendors[id]
	if v == nil {
		return application.Missing
	}
	if v.Status != from {
		return application.Conflict
	}
	v.Status = to
	return application.OK
}

func (o *Office) Revise(id string, limit, days int) application.Status {
	v := o.Vendors[id]
	if v == nil {
		return application.Missing
	}
	if !validCredit(limit, days) {
		return application.Invalid
	}
	if v.Exposure > limit {
		return "exposure"
	}
	v.Limit, v.Days = limit, days
	return application.OK
}
