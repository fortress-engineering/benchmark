package sales

import "network/application"

type Tariff struct {
	SKU, Currency          string
	Price, Minimum, Expiry int
	Active                 bool
}

type Deal struct {
	Buyer, SKU                      string
	Price, Units, Available, Expiry int
}

type Promotion struct {
	SKU, Currency                      string
	Allowance, Rate, Remaining, Expiry int
}

func validUnits(n int) bool     { return n > 0 && n <= 10000 }
func validPrice(price int) bool { return price > 0 && price <= 100000 }

func (o *Office) Tariff(id string, t Tariff) application.Status {
	if o.Tariffs[id] != nil {
		return application.Duplicate
	}
	if !validPrice(t.Price) || !validUnits(t.Minimum) || t.Expiry < o.Today {
		return application.Invalid
	}
	t.Active = true
	o.Tariffs[id] = &t
	return application.OK
}

func (o *Office) Retire(id string) application.Status {
	t := o.Tariffs[id]
	if t == nil {
		return application.Missing
	}
	if !t.Active {
		return application.Conflict
	}
	t.Active = false
	return application.OK
}

func (o *Office) Deal(id string, d Deal) application.Status {
	if o.Deals[id] != nil {
		return application.Duplicate
	}
	b := o.Buyers[d.Buyer]
	if b == nil {
		return application.Missing
	}
	if b.Status == "blocked" {
		return "blocked"
	}
	if !validPrice(d.Price) || !validUnits(d.Units) || d.Expiry < o.Today {
		return application.Invalid
	}
	d.Available = d.Units
	o.Deals[id] = &d
	return application.OK
}

func (o *Office) Promotion(id string, p Promotion) application.Status {
	if o.Promotions[id] != nil {
		return application.Duplicate
	}
	if p.Allowance <= 0 || p.Rate <= 0 || p.Rate >= 10000 || p.Expiry < o.Today {
		return application.Invalid
	}
	p.Remaining = p.Allowance
	o.Promotions[id] = &p
	return application.OK
}
