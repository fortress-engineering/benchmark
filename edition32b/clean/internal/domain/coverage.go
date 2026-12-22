package domain

const LastServiceDay = 365000

func serviceQuantity(n int) bool { return n > 0 && n <= 1_000_000 }

type Policy struct {
	SKU                                string
	Limit, MaxClaims, Term, Deductible int
	Retired                            bool
}

func (p Policy) Valid() bool {
	return serviceQuantity(p.Limit) && serviceQuantity(p.MaxClaims) &&
		p.Term > 0 && p.Term <= 3650 && p.Deductible >= 0 && p.Deductible < p.Limit
}

type Device struct {
	Order, Policy, Owner, Status, OpenTicket string
	Start, Expiry, Claims, Remaining         int
	Applied                                  map[string]bool
}

func (p Policy) Activate(order, policy, owner string, today int) *Device {
	return &Device{Order: order, Policy: policy, Owner: owner, Status: "active",
		Start: today, Expiry: today + p.Term, Remaining: p.Limit, Applied: make(map[string]bool)}
}

func (d Device) CheckOwner(actor string) Fault {
	if d.Status != "active" {
		return Conflict
	}
	if actor != d.Owner {
		return Forbidden
	}
	return ""
}

func (d *Device) ChangeOwner(actor, successor string, retire bool) Fault {
	if f := d.CheckOwner(actor); f != "" {
		return f
	}
	if !retire && successor == actor {
		return Invalid
	}
	if d.OpenTicket != "" {
		return "busy"
	}
	if retire {
		d.Status = "retired"
	} else {
		d.Owner = successor
	}
	return ""
}

type Bulletin struct {
	SKU, Site, Status string
	End, AppliedCount int
}

func (b Bulletin) Eligible(today int, sku, site string, applied bool) Fault {
	if b.Status != "active" || b.End < today {
		return "expired"
	}
	if b.SKU != sku || b.Site != site {
		return "mismatch"
	}
	if applied {
		return "duplicate"
	}
	return ""
}

// A bulletin replaces the ordinary claim, even if lifted during repair.
func (d *Device) RecordRepair(t Ticket, b *Bulletin) {
	if t.Recall != "" {
		b.AppliedCount++
		d.Applied[t.Recall] = true
		return
	}
	d.Claims++
	d.Remaining -= t.Agreed.Benefit
}
