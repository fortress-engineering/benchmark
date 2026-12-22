package sales

import "network/application"

type Request struct {
	Buyer, SKU, Site, Promo string
	Units, TaxRate, Expiry  int
}

type Offer struct {
	Request
	Tariff, Deal, RateID, Status     string
	List, Discount, Tax, Gross, Base int
}

func (o *Office) tariffFor(q Request, currency string) string {
	best := ""
	for id, t := range o.Tariffs {
		if !t.Active || t.Currency != currency || t.SKU != q.SKU || t.Minimum > q.Units || t.Expiry < q.Expiry {
			continue
		}
		if best == "" || t.Price < o.Tariffs[best].Price || (t.Price == o.Tariffs[best].Price && id < best) {
			best = id
		}
	}
	return best
}

func (o *Office) dealFor(q Request, price int) string {
	best := ""
	for id, d := range o.Deals {
		if d.Buyer != q.Buyer || d.SKU != q.SKU || d.Available < q.Units || d.Expiry < q.Expiry {
			continue
		}
		if d.Price < price || (d.Price == price && id < best) {
			best, price = id, d.Price
		}
	}
	return best
}

func (o *Office) Quote(id string, q Request) application.Status {
	if o.Offers[id] != nil {
		return application.Duplicate
	}
	b := o.Buyers[q.Buyer]
	if b == nil {
		return application.Missing
	}
	if b.Status == "blocked" {
		return "blocked"
	}
	if !validUnits(q.Units) || q.TaxRate < 0 || q.TaxRate > 10000 || q.Expiry < o.Today {
		return application.Invalid
	}
	rate := o.Current[b.Currency]
	if rate == "" {
		return "unpriced"
	}
	tariff := o.tariffFor(q, b.Currency)
	if tariff == "" {
		return "unpriced"
	}
	price := o.Tariffs[tariff].Price
	deal := o.dealFor(q, price)
	if deal != "" {
		price = o.Deals[deal].Price
	}
	f := &Offer{Request: q, Tariff: tariff, Deal: deal, RateID: rate, Status: "open", List: price * q.Units}
	if q.Promo != "" {
		p := o.Promotions[q.Promo]
		if p == nil {
			return application.Missing
		}
		if p.SKU != q.SKU || p.Currency != b.Currency || p.Expiry < q.Expiry {
			return "mismatch"
		}
		f.Discount = min(fraction(f.List, p.Rate, 10000), p.Remaining)
	}
	net := f.List - f.Discount
	f.Tax = fraction(net, q.TaxRate, 10000)
	f.Gross = net + f.Tax
	f.Base = o.Rates[rate].Convert(f.Gross)
	if f.Gross == 0 || f.Base == 0 {
		return "dust"
	}
	o.Offers[id] = f
	return application.OK
}

func (o *Office) Abandon(id string) application.Status {
	f := o.Offers[id]
	if f == nil {
		return application.Missing
	}
	if f.Status != "open" {
		return application.Conflict
	}
	f.Status = "withdrawn"
	return application.OK
}
