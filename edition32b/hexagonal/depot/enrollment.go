package depot

import "network/application"

type Policy struct {
	SKU                                string
	Limit, MaxClaims, Term, Deductible int
	Active                             bool
}

func (d *Depot) Policy(id, sku string, limit, claims, term, deductible int) application.Status {
	if d.Policies[id] != nil {
		return application.Duplicate
	}
	if !positive(limit) || !positive(claims) || term < 1 || term > 3650 || deductible < 0 || deductible >= limit {
		return application.Invalid
	}
	d.Policies[id] = &Policy{SKU: sku, Limit: limit, MaxClaims: claims, Term: term, Deductible: deductible, Active: true}
	return application.OK
}

func (d *Depot) Retire(id string) application.Status {
	p := d.Policies[id]
	if p == nil {
		return application.Missing
	}
	if !p.Active {
		return application.Conflict
	}
	p.Active = false
	return application.OK
}

type Device struct {
	Order, Policy, Owner, Status, OpenTicket string
	Start, Expiry, Claims, Remaining         int
}

// Retiring a serial never returns its slot to the order.
func (d *Depot) enrolled(order string) int {
	n := 0
	for _, device := range d.Devices {
		if device.Order == order {
			n++
		}
	}
	return n
}

func (d *Depot) Enroll(id, order, policy, owner string, source Entitlements) application.Status {
	if d.Devices[id] != nil {
		return application.Duplicate
	}
	p := d.Policies[policy]
	if p == nil {
		return application.Missing
	}
	if !p.Active {
		return application.Conflict
	}
	e, status := source.Entitlement(order)
	if status != application.OK {
		return status
	}
	if e.SKU != p.SKU {
		return "mismatch"
	}
	if d.enrolled(order) >= e.Remaining {
		return application.Shortage
	}
	d.Devices[id] = &Device{Order: order, Policy: policy, Owner: owner, Status: "active", Start: d.Today, Expiry: d.Today + p.Term, Remaining: p.Limit}
	return application.OK
}

func (v *Device) ownedBy(actor string) application.Status {
	if v == nil {
		return application.Missing
	}
	if v.Status != "active" {
		return application.Conflict
	}
	if v.Owner != actor {
		return application.Forbidden
	}
	return application.OK
}

func (d *Depot) Transfer(id, newOwner, actor string) application.Status {
	v := d.Devices[id]
	if status := v.ownedBy(actor); status != application.OK {
		return status
	}
	if newOwner == actor {
		return application.Invalid
	}
	if v.OpenTicket != "" {
		return "busy"
	}
	v.Owner = newOwner
	return application.OK
}

func (d *Depot) RetireDevice(id, actor string) application.Status {
	v := d.Devices[id]
	if status := v.ownedBy(actor); status != application.OK {
		return status
	}
	if v.OpenTicket != "" {
		return "busy"
	}
	v.Status = "retired"
	return application.OK
}
