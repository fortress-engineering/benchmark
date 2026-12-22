// Package quoting owns price selection and finite commercial allowances.
package quoting

import "network/decision"

type Catalog struct {
	Tariffs map[string]*Tariff
	Deals   map[string]*Deal
	Pools   map[string]*Promotion
	Offers  map[string]*Offer
}

func New() Catalog {
	return Catalog{map[string]*Tariff{}, map[string]*Deal{}, map[string]*Promotion{}, map[string]*Offer{}}
}

type Tariff struct {
	SKU, Currency          string
	Price, Minimum, Expiry int
	Retired                bool
}
type Deal struct {
	Buyer, SKU                      string
	Price, Units, Available, Expiry int
}
type Promotion struct {
	SKU, Currency                      string
	Allowance, Rate, Remaining, Expiry int
}

func validQuantity(n int) bool { return n > 0 && n <= 10000 }
func validPrice(n int) bool    { return n > 0 && n <= 100000 }

func (c Catalog) List(id string, t Tariff, today int) decision.Code {
	if c.Tariffs[id] != nil {
		return decision.Duplicate
	}
	if !validPrice(t.Price) || !validQuantity(t.Minimum) || t.Expiry < today {
		return decision.Invalid
	}
	c.Tariffs[id] = &t
	return decision.OK
}
func (t *Tariff) Retire() decision.Code {
	if t == nil {
		return decision.Missing
	}
	if t.Retired {
		return decision.Conflict
	}
	t.Retired = true
	return decision.OK
}
func (c Catalog) Negotiate(id string, d Deal, eligibility decision.Code, today int) decision.Code {
	if c.Deals[id] != nil {
		return decision.Duplicate
	}
	if eligibility != decision.OK {
		return eligibility
	}
	if !validPrice(d.Price) || !validQuantity(d.Units) || d.Expiry < today {
		return decision.Invalid
	}
	d.Available = d.Units
	c.Deals[id] = &d
	return decision.OK
}
func (c Catalog) Promote(id string, p Promotion, today int) decision.Code {
	if c.Pools[id] != nil {
		return decision.Duplicate
	}
	if p.Allowance <= 0 || p.Rate <= 0 || p.Rate >= 10000 || p.Expiry < today {
		return decision.Invalid
	}
	p.Remaining = p.Allowance
	c.Pools[id] = &p
	return decision.OK
}

func (c Catalog) selectPrice(r Request, currency string) (tariff, deal string, price int) {
	for id, t := range c.Tariffs {
		if t.Retired || t.SKU != r.SKU || t.Currency != currency || t.Minimum > r.Units || t.Expiry < r.Expiry {
			continue
		}
		if tariff == "" || t.Price < price || t.Price == price && id < tariff {
			tariff, price = id, t.Price
		}
	}
	if tariff == "" {
		return
	}
	// An equal-price deal cannot displace the tariff.
	for id, d := range c.Deals {
		if d.Buyer != r.Buyer || d.SKU != r.SKU || d.Available < r.Units || d.Expiry < r.Expiry {
			continue
		}
		if d.Price < price || d.Price == price && id < deal {
			deal, price = id, d.Price
		}
	}
	return
}
