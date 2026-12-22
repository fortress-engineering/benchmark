package warranty

import "network/decision"

type Bulletin struct {
	SKU, Site, Status string
	End               int
	Applied           map[string]bool
}

func (r Register) Recall(id, sku, site string, end, today int) decision.Code {
	if r.Recalls[id] != nil {
		return decision.Duplicate
	}
	if end < today || end > 365000 {
		return decision.Invalid
	}
	r.Recalls[id] = &Bulletin{SKU: sku, Site: site, End: end, Status: "active", Applied: map[string]bool{}}
	return decision.OK
}
func (b *Bulletin) Lift() decision.Code {
	if b == nil {
		return decision.Missing
	}
	if b.Status != "active" {
		return decision.Conflict
	}
	b.Status = "lifted"
	return decision.OK
}
func (b *Bulletin) eligible(serial, sku, site string, today int) decision.Code {
	if b == nil {
		return decision.Missing
	}
	if b.Status != "active" || today > b.End {
		return "expired"
	}
	if b.SKU != sku || b.Site != site {
		return "mismatch"
	}
	if b.Applied[serial] {
		return decision.Duplicate
	}
	return decision.OK
}

// Exclusive intake keeps the ceiling unchanged through consent.
type Coverage struct {
	Covered             bool
	Deductible, Ceiling int
}

func (r Register) Authorize(ticket, serial, owner, site, recall string, today int, sales Sales) (Coverage, decision.Code) {
	v := r.Devices[serial]
	if d := v.ownedBy(owner); d != decision.OK {
		return Coverage{}, d
	}
	if v.Ticket != "" {
		return Coverage{}, "busy"
	}
	p := r.Policies[v.Policy]
	if recall != "" {
		if d := r.Recalls[recall].eligible(serial, p.SKU, site, today); d != decision.OK {
			return Coverage{}, d
		}
	}
	rights, d := sales.Entitlement(v.Order)
	if d != decision.OK {
		return Coverage{}, d
	}
	if rights.Remaining < r.Enrolled[v.Order] {
		return Coverage{}, "review"
	}
	v.Ticket = ticket
	return Coverage{Covered: recall != "" || today <= v.Expiry && v.Claims < p.Claims, Deductible: p.Deductible, Ceiling: v.Remaining}, decision.OK
}

func (r Register) Record(serial, ticket, recall string, benefit int) {
	v := r.Devices[serial]
	if v.Ticket != ticket {
		panic("completion without device lock")
	}
	if recall != "" {
		r.Recalls[recall].Applied[serial] = true
		return
	}
	v.Claims++
	v.Remaining -= benefit
}
