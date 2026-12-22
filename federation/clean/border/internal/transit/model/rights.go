package model

type Allocation struct{ Held, Sent int }

func (a Allocation) Remaining(limit int) int { return limit - a.Held - a.Sent }

type Batch struct {
	Delivery, Item, SKU, Site             string
	Units                                 int
	Status, Declaration, Importer, Origin string
	Allocation
}

func (b *Batch) Require(status string) string {
	if b == nil {
		return "missing"
	}
	if b.Status != status {
		return "conflict"
	}
	return ""
}

type Right struct {
	Destination, SKU string
	Expiry, Quota    int
	Status           string
	Allocation
}

func (r *Right) Active() string {
	if r == nil {
		return "missing"
	}
	if r.Status != "active" {
		return "conflict"
	}
	return ""
}

// Every booking consumes both a customs entitlement and a destination quota.
type Rights struct {
	Batch *Batch
	Right *Right
}

func (p Rights) Book(day, units int) string {
	b, r := p.Batch, p.Right
	if err := b.Require("available"); err != "" {
		return err
	}
	if err := r.Active(); err != "" {
		return err
	}
	if b.SKU != r.SKU {
		return "mismatch"
	}
	if b.Origin == r.Destination {
		return "domestic"
	}
	if day > r.Expiry {
		return "expired"
	}
	if units <= 0 || units > 1000000 {
		return "invalid"
	}
	if units > b.Remaining(b.Units) {
		return "shortage"
	}
	if units > r.Remaining(r.Quota) {
		return "quota"
	}
	b.Held += units
	r.Held += units
	return ""
}
func (p Rights) Release(units int) {
	p.Batch.Held -= units
	p.Right.Held -= units
}
func (p Rights) Dispatch(units int) {
	p.Release(units)
	p.Batch.Sent += units
	p.Right.Sent += units
}
