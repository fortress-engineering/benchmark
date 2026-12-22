package subscription

import "network/application"

type Tariff struct {
	SKU, Status                           string
	Duration, Flat, Included, BasisPoints int
	Bands                                 []string
}

type Band struct {
	Upper, Rate int
}

const maxUsage = 10_000_000

func (r *Register) Plan(id, sku string, duration, flat, included, basisPoints int) application.Status {
	if r.Plans[id] != nil {
		return application.Duplicate
	}
	if duration < 2 || duration > 90 || flat < 1 || flat > 1_000_000 ||
		included < 0 || included > 100_000 || basisPoints < 0 || basisPoints > 10_000 {
		return application.Invalid
	}
	r.Plans[id] = &Tariff{SKU: sku, Status: "active", Duration: duration,
		Flat: flat, Included: included, BasisPoints: basisPoints}
	return application.OK
}

func (r *Register) Band(id, plan string, upper, rate int) application.Status {
	if _, exists := r.Bands[id]; exists {
		return application.Duplicate
	}
	p := r.Plans[plan]
	if p == nil {
		return application.Missing
	}
	if p.Status != "active" {
		return application.Conflict
	}
	n := len(p.Bands)
	if upper < 1 || upper > maxUsage || (n > 0 && upper <= r.Bands[p.Bands[n-1]].Upper) || rate < 1 || rate > 10_000 {
		return application.Invalid
	}
	if n >= 12 {
		return "limit"
	}
	r.Bands[id] = Band{Upper: upper, Rate: rate}
	p.Bands = append(p.Bands, id)
	return application.OK
}

func (r *Register) Seal(id string) application.Status {
	p := r.Plans[id]
	if p == nil {
		return application.Missing
	}
	if p.Status != "active" {
		return application.Conflict
	}
	if len(p.Bands) == 0 {
		return "empty"
	}
	p.Status = "sealed"
	return application.OK
}

func (r *Register) Withdraw(id string) application.Status {
	p := r.Plans[id]
	if p == nil {
		return application.Missing
	}
	if p.Status != "sealed" {
		return application.Conflict
	}
	p.Status = "retired"
	return application.OK
}

type Price struct {
	Flat, IncludedUsed, Excess, Variable, Tax, Total int
}

func (r *Register) Price(plan string, units int) (Price, application.Status) {
	p := r.Plans[plan]
	if p == nil {
		return Price{}, application.Missing
	}
	if p.Status == "active" {
		return Price{}, application.Conflict
	}
	if units < 0 || units > maxUsage {
		return Price{}, application.Invalid
	}
	price := Price{Flat: p.Flat, IncludedUsed: min(units, p.Included)}
	price.Excess = units - price.IncludedUsed
	lower := 0
	for _, id := range p.Bands {
		band := r.Bands[id]
		price.Variable += (min(price.Excess, band.Upper) - lower) * band.Rate
		lower = band.Upper
		if lower >= price.Excess {
			break
		}
	}
	if lower < price.Excess {
		return Price{}, "ceiling"
	}
	base := price.Flat + price.Variable
	price.Tax = base * p.BasisPoints / 10_000
	price.Total = base + price.Tax
	return price, application.OK
}
