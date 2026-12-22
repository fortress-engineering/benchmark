// Package sourcing manages supplier risk and competitive selection.
package sourcing

import "network/decision"

type Vendor struct {
	Kind, Status          string
	Limit, Days, Exposure int
}

func (v *Vendor) SetSuspended(suspend bool) decision.Code {
	if v == nil {
		return decision.Missing
	}
	if suspend == (v.Status == "suspended") {
		return decision.Conflict
	}
	if suspend {
		v.Status = "suspended"
	} else {
		v.Status = "active"
	}
	return decision.OK
}

func (v *Vendor) Revise(limit, days int) decision.Code {
	if v == nil {
		return decision.Missing
	}
	if limit <= 0 || days < 1 || days > 120 {
		return decision.Invalid
	}
	if limit < v.Exposure {
		return "exposure"
	}
	v.Limit, v.Days = limit, days
	return decision.OK
}

func (v *Vendor) Release(gross int) {
	if gross <= 0 || gross > v.Exposure {
		panic("unbacked commitment")
	}
	v.Exposure -= gross
}

type Agreement struct {
	Vendor, SKU, Status      string
	Price, Lot, Rate, Expiry int
}

func (a *Agreement) Rescind() decision.Code {
	if a == nil {
		return decision.Missing
	}
	if a.Status != "active" {
		return decision.Conflict
	}
	a.Status = "rescinded"
	return decision.OK
}

type Register struct {
	Vendors    map[string]*Vendor
	Agreements map[string]*Agreement
}

func (r Register) Enroll(id, kind string, limit, days int) decision.Code {
	if r.Vendors[id] != nil {
		return decision.Duplicate
	}
	if kind != "domestic" && kind != "import" {
		return decision.Invalid
	}
	v := &Vendor{Kind: kind, Status: "active"}
	if d := v.Revise(limit, days); d != decision.OK {
		return d
	}
	r.Vendors[id] = v
	return decision.OK
}

func (r Register) Sign(id string, a Agreement, today int) decision.Code {
	if r.Agreements[id] != nil {
		return decision.Duplicate
	}
	v := r.Vendors[a.Vendor]
	if v == nil {
		return decision.Missing
	}
	if v.Status != "active" {
		return "suspended"
	}
	if a.Price < 1 || a.Price > 100000 || a.Lot <= 0 || a.Rate < 0 || a.Rate > 5000 || a.Expiry < today {
		return decision.Invalid
	}
	a.Status = "active"
	r.Agreements[id] = &a
	return decision.OK
}

func (r Register) applicable(a *Agreement, sku string, today int) decision.Code {
	if a == nil {
		return decision.Missing
	}
	if a.SKU != sku {
		return "mismatch"
	}
	if a.Status != "active" || today > a.Expiry {
		return "expired"
	}
	if r.Vendors[a.Vendor].Status != "active" {
		return "suspended"
	}
	return decision.OK
}
