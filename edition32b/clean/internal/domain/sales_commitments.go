package domain

type Sale struct {
	Offer, Actor, Status, Picker, Invoice string
	ShippedDay, DeliveredDay              int
}

// Quotes are nonexclusive. Recheck the finite resources against the
// frozen terms together, before consuming any of them.
type Commitment struct {
	Offer *Offer
	Buyer *Buyer
	Deal  *Deal
	Promo *Promotion
}

func (c Commitment) Confirm(today, pastDue int) Fault {
	o, b := c.Offer, c.Buyer
	if o.Status != "open" {
		return Conflict
	}
	if o.Expiry < today {
		return "expired"
	}
	if b.Status == "blocked" {
		return "blocked"
	}
	if pastDue > 0 {
		return "overdue"
	}
	if c.Deal != nil && c.Deal.Available < o.Units {
		return "quota"
	}
	if c.Promo != nil && c.Promo.Remaining < o.Discount {
		return "budget"
	}
	if o.Base > b.Limit-b.Exposure {
		return "credit"
	}
	c.adjust(1)
	o.Status = "won"
	return ""
}

func (c Commitment) adjust(direction int) {
	c.Buyer.Exposure += direction * c.Offer.Base
	if c.Deal != nil {
		c.Deal.Available -= direction * c.Offer.Units
	}
	if c.Promo != nil {
		c.Promo.Remaining -= direction * c.Offer.Discount
	}
}

func (s *Sale) Cancel(c Commitment) {
	c.adjust(-1)
	s.Status = "cancelled"
}

func (s *Sale) Decide(actor string, recall bool) Fault {
	if s.Status != "reserved" {
		return Conflict
	}
	if actor == s.Actor {
		return Forbidden
	}
	if recall {
		s.Status = "recalling"
	} else {
		s.Status, s.Picker = "picking", actor
	}
	return ""
}
