package quoting

import (
	"network/decision"
	"network/exchange"
)

type Request struct {
	Buyer, SKU, Site, Promo string
	Units, TaxRate, Expiry  int
}
type Offer struct {
	Request
	Tariff, Deal, RateID, Status     string
	List, Discount, Tax, Gross, Base int
}

func (c Catalog) Quote(id string, r Request, eligibility decision.Code, rate exchange.Rate, today int) decision.Code {
	if c.Offers[id] != nil {
		return decision.Duplicate
	}
	if eligibility != decision.OK {
		return eligibility
	}
	if !validQuantity(r.Units) || r.TaxRate < 0 || r.TaxRate > 10000 || r.Expiry < today {
		return decision.Invalid
	}
	if rate.ID == "" {
		return "unpriced"
	}
	tariff, deal, price := c.selectPrice(r, rate.Currency)
	if tariff == "" {
		return "unpriced"
	}
	o := &Offer{Request: r, Tariff: tariff, Deal: deal, RateID: rate.ID, List: price * r.Units, Status: "open"}
	if r.Promo != "" {
		p := c.Pools[r.Promo]
		if p == nil {
			return decision.Missing
		}
		if p.SKU != r.SKU || p.Currency != rate.Currency || p.Expiry < r.Expiry {
			return "mismatch"
		}
		o.Discount = min(p.Remaining, exchange.Share(o.List, p.Rate, 10000))
	}
	net := o.List - o.Discount
	o.Tax = exchange.Share(net, r.TaxRate, 10000)
	o.Gross = net + o.Tax
	o.Base = rate.Convert(o.Gross)
	if o.Gross <= 0 || o.Base <= 0 {
		return "dust"
	}
	c.Offers[id] = o
	return decision.OK
}

func (o *Offer) Abandon() decision.Code {
	if o == nil {
		return decision.Missing
	}
	if o.Status != "open" {
		return decision.Conflict
	}
	o.Status = "withdrawn"
	return decision.OK
}
func (o *Offer) OpenOn(today int) decision.Code {
	if o == nil {
		return decision.Missing
	}
	if o.Status != "open" {
		return decision.Conflict
	}
	if today > o.Expiry {
		return "expired"
	}
	return decision.OK
}

// Win consumes only the quantities frozen in the offer. Credit approval
// and fulfillment creation share this transaction's private snapshot.
func (c Catalog) Win(o *Offer) decision.Code {
	d, p := c.Deals[o.Deal], c.Pools[o.Promo]
	if d != nil && d.Available < o.Units {
		return "quota"
	}
	if p != nil && p.Remaining < o.Discount {
		return "budget"
	}
	if d != nil {
		d.Available -= o.Units
	}
	if p != nil {
		p.Remaining -= o.Discount
	}
	o.Status = "won"
	return decision.OK
}

func (c Catalog) RestoreAllowances(o *Offer) {
	if d := c.Deals[o.Deal]; d != nil {
		d.Available += o.Units
	}
	if p := c.Pools[o.Promo]; p != nil {
		p.Remaining += o.Discount
	}
}
