// Package warranty owns the installed base and the exclusive right to
// open a repair on each device.
package warranty

import "network/decision"

type Policy struct {
	SKU                               string
	Benefit, Claims, Term, Deductible int
	Retired                           bool
}
type Device struct {
	Order, Policy, Owner, Status, Ticket string
	Start, Expiry, Claims, Remaining     int
}
type Register struct {
	Policies map[string]*Policy
	Devices  map[string]*Device
	Enrolled map[string]int
	Recalls  map[string]*Bulletin
}

func New() Register {
	return Register{Policies: map[string]*Policy{}, Devices: map[string]*Device{}, Enrolled: map[string]int{}, Recalls: map[string]*Bulletin{}}
}

func (r Register) Publish(id string, p Policy) decision.Code {
	if r.Policies[id] != nil {
		return decision.Duplicate
	}
	if p.Benefit < 1 || p.Benefit > 1000000 || p.Claims < 1 || p.Claims > 1000000 || p.Term < 1 || p.Term > 3650 || p.Deductible < 0 || p.Deductible >= p.Benefit {
		return decision.Invalid
	}
	r.Policies[id] = &p
	return decision.OK
}
func (p *Policy) Retire() decision.Code {
	if p == nil {
		return decision.Missing
	}
	if p.Retired {
		return decision.Conflict
	}
	p.Retired = true
	return decision.OK
}

type Entitlement struct {
	SKU       string
	Remaining int
}
type Sales interface {
	Entitlement(order string) (Entitlement, decision.Code)
}

func (r Register) Enroll(serial, order, key, owner string, today int, sales Sales) decision.Code {
	if r.Devices[serial] != nil {
		return decision.Duplicate
	}
	p := r.Policies[key]
	if p == nil {
		return decision.Missing
	}
	if p.Retired {
		return decision.Conflict
	}
	rights, d := sales.Entitlement(order)
	if d != decision.OK {
		return d
	}
	if rights.SKU != p.SKU {
		return "mismatch"
	}
	if r.Enrolled[order] >= rights.Remaining {
		return "shortage"
	}
	r.Enrolled[order]++
	r.Devices[serial] = &Device{Order: order, Policy: key, Owner: owner, Status: "active", Start: today, Expiry: today + p.Term, Remaining: p.Benefit}
	return decision.OK
}

func (v *Device) ownedBy(actor string) decision.Code {
	if v == nil {
		return decision.Missing
	}
	if v.Status != "active" {
		return decision.Conflict
	}
	if v.Owner != actor {
		return decision.Forbidden
	}
	return decision.OK
}
func (v *Device) Transfer(actor, next string) decision.Code {
	if d := v.ownedBy(actor); d != decision.OK {
		return d
	}
	if actor == next {
		return decision.Invalid
	}
	if v.Ticket != "" {
		return "busy"
	}
	v.Owner = next
	return decision.OK
}
func (v *Device) Retire(actor string) decision.Code {
	if d := v.ownedBy(actor); d != decision.OK {
		return d
	}
	if v.Ticket != "" {
		return "busy"
	}
	v.Status = "retired"
	return decision.OK
}

func (v *Device) Unlock(ticket string) {
	if v.Ticket != ticket {
		panic("repair does not own device lock")
	}
	v.Ticket = ""
}
