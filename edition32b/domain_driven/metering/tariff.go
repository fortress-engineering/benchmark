// Package metering owns telemetry commitments and the usage priced against them.
package metering

import "network/decision"

const maxUsage = 10_000_000

type Catalog struct {
	Plans     map[string]*Tariff
	BandPlans map[string]string
}

type Tariff struct {
	SKU, Status string
	Duration    int
	Rates       Rates
}

type Rates struct {
	Flat, Included, BasisPoints int
	Bands                       []Band
}

type Band struct {
	ID             string
	Through, Price int
}

func NewCatalog() Catalog {
	return Catalog{Plans: map[string]*Tariff{}, BandPlans: map[string]string{}}
}

func (c Catalog) Plan(id, sku string, duration, flat, included, tax int) decision.Code {
	if c.Plans[id] != nil {
		return decision.Duplicate
	}
	if duration < 2 || duration > 90 || flat < 1 || flat > 1_000_000 || included < 0 || included > 100_000 || tax < 0 || tax > 10_000 {
		return decision.Invalid
	}
	c.Plans[id] = &Tariff{SKU: sku, Status: "active", Duration: duration, Rates: Rates{Flat: flat, Included: included, BasisPoints: tax}}
	return decision.OK
}

func (p *Tariff) require(status string) decision.Code {
	if p == nil {
		return decision.Missing
	}
	if p.Status != status {
		return decision.Conflict
	}
	return decision.OK
}

func (c Catalog) Band(id, plan string, through, price int) decision.Code {
	if _, ok := c.BandPlans[id]; ok {
		return decision.Duplicate
	}
	p := c.Plans[plan]
	if d := p.require("active"); d != decision.OK {
		return d
	}
	if through <= p.Rates.lastThreshold() || through > maxUsage || price < 1 || price > 10_000 {
		return decision.Invalid
	}
	if len(p.Rates.Bands) >= 12 {
		return "limit"
	}
	p.Rates.Bands = append(p.Rates.Bands, Band{id, through, price})
	c.BandPlans[id] = plan
	return decision.OK
}

func (p *Tariff) Seal() decision.Code {
	if d := p.require("active"); d != decision.OK {
		return d
	}
	if len(p.Rates.Bands) == 0 {
		return "empty"
	}
	p.Status = "sealed"
	return decision.OK
}

func (p *Tariff) Withdraw() decision.Code {
	if d := p.require("sealed"); d != decision.OK {
		return d
	}
	p.Status = "retired"
	return decision.OK
}

type Price struct {
	Flat, IncludedUsed, Excess, Variable, Tax, Total int
}

func (r Rates) lastThreshold() int {
	if len(r.Bands) == 0 {
		return 0
	}
	return r.Bands[len(r.Bands)-1].Through
}

func (r Rates) fits(units int) bool {
	return units <= maxUsage && units <= r.Included+r.lastThreshold()
}

// Price a cumulative reading. Each band starts at the previous excess threshold.
func (r Rates) charge(units int) Price {
	p := Price{Flat: r.Flat, IncludedUsed: min(units, r.Included)}
	p.Excess = units - p.IncludedUsed
	lower := 0
	for _, b := range r.Bands {
		p.Variable += (min(p.Excess, b.Through) - lower) * b.Price
		if p.Excess <= b.Through {
			break
		}
		lower = b.Through
	}
	p.Tax = (p.Flat + p.Variable) * r.BasisPoints / 10_000
	p.Total = p.Flat + p.Variable + p.Tax
	return p
}

func (p *Tariff) Price(units int) (Price, decision.Code) {
	if p == nil {
		return Price{}, decision.Missing
	}
	if p.Status == "active" {
		return Price{}, decision.Conflict
	}
	if units < 0 || units > maxUsage {
		return Price{}, decision.Invalid
	}
	if !p.Rates.fits(units) {
		return Price{}, "ceiling"
	}
	return p.Rates.charge(units), decision.OK
}
