package domain

type ExchangeRate struct {
	Currency string
	Amount   int
}

func (r ExchangeRate) Valid() bool             { return r.Amount >= 1 && r.Amount <= 50_000 }
func (r ExchangeRate) Convert(foreign int) int { return basisPoints(foreign, r.Amount) }

func basisPoints(amount, rate int) int { return (amount*rate + 5000) / 10000 }
func validQuantity(n int) bool         { return n >= 1 && n <= 10_000 }

type Tariff struct {
	Currency, SKU          string
	Price, Minimum, Expiry int
	Retired                bool
}

func (t Tariff) Valid(today int) bool {
	return t.Price >= 1 && t.Price <= 100_000 && validQuantity(t.Minimum) && t.Expiry >= today
}

type Deal struct {
	Buyer, SKU                      string
	Price, Units, Available, Expiry int
}

func (d Deal) Valid(today int) bool {
	return d.Price >= 1 && d.Price <= 100_000 && validQuantity(d.Units) && d.Expiry >= today
}

type Promotion struct {
	SKU, Currency                      string
	Allowance, Rate, Remaining, Expiry int
}

func (p Promotion) Valid(today int) bool {
	return p.Allowance > 0 && p.Rate > 0 && p.Rate < 10000 && p.Expiry >= today
}

type Offer struct {
	Buyer, SKU, Site, Tariff, Deal, Promo, RateID, Status string
	Units, List, Discount, Tax, Gross, Base, Expiry       int
}

func (o Offer) Valid(today, tax int) bool {
	return validQuantity(o.Units) && tax >= 0 && tax <= 10000 && o.Expiry >= today
}

// A negotiated price must beat a qualifying tariff, even when no
// other deal competes for this buyer.
func (o *Offer) SelectPrice(currency string, tariffs map[string]*Tariff, deals map[string]*Deal) Fault {
	price := 0
	for id, t := range tariffs {
		if t.Retired || t.Currency != currency || t.SKU != o.SKU || t.Minimum > o.Units || t.Expiry < o.Expiry {
			continue
		}
		if o.Tariff == "" || t.Price < price || t.Price == price && id < o.Tariff {
			o.Tariff, price = id, t.Price
		}
	}
	if o.Tariff == "" {
		return "unpriced"
	}
	for id, d := range deals {
		if d.Buyer != o.Buyer || d.SKU != o.SKU || d.Available < o.Units || d.Expiry < o.Expiry {
			continue
		}
		if d.Price < price || d.Price == price && id < o.Deal {
			o.Deal, price = id, d.Price
		}
	}
	o.List = price * o.Units
	return ""
}

func (o *Offer) Freeze(rate ExchangeRate, tax int, promo *Promotion) Fault {
	if promo != nil {
		if promo.SKU != o.SKU || promo.Currency != rate.Currency || promo.Expiry < o.Expiry {
			return "mismatch"
		}
		o.Discount = min(promo.Remaining, basisPoints(o.List, promo.Rate))
	}
	net := o.List - o.Discount
	o.Tax = basisPoints(net, tax)
	o.Gross = net + o.Tax
	o.Base = rate.Convert(o.Gross)
	if o.Gross == 0 || o.Base == 0 {
		return "dust"
	}
	o.Status = "open"
	return ""
}

func (o *Offer) Abandon() Fault {
	if o.Status != "open" {
		return Conflict
	}
	o.Status = "withdrawn"
	return ""
}
