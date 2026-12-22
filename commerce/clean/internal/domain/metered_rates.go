package domain

const maxMeteredUnits = 10_000_000

type RateBand struct {
	Upper, Rate int
}

type MeteredPlan struct {
	SKU, Status                           string
	Duration, Flat, Included, BasisPoints int
	Bands                                 []RateBand
}

func (p MeteredPlan) Valid() bool {
	return p.Duration >= 2 && p.Duration <= 90 && p.Flat > 0 && p.Flat <= 1_000_000 &&
		p.Included >= 0 && p.Included <= 100_000 && p.BasisPoints >= 0 && p.BasisPoints <= 10_000
}

func (p *MeteredPlan) AddBand(upper, rate int) Fault {
	if p.Status != "active" {
		return Conflict
	}
	last := 0
	if n := len(p.Bands); n > 0 {
		last = p.Bands[n-1].Upper
	}
	if upper <= last || upper > maxMeteredUnits || rate < 1 || rate > 10_000 {
		return Invalid
	}
	if len(p.Bands) >= 12 {
		return "limit"
	}
	p.Bands = append(p.Bands, RateBand{Upper: upper, Rate: rate})
	return ""
}

func (p *MeteredPlan) Seal() Fault {
	if p.Status != "active" {
		return Conflict
	}
	if len(p.Bands) == 0 {
		return "empty"
	}
	p.Status = "sealed"
	return ""
}

type MeteredPrice struct {
	Flat, IncludedUsed, Excess, Variable, Tax int
}

func (v MeteredPrice) Total() int { return v.Flat + v.Variable + v.Tax }

// Band thresholds are cumulative and start after the included allowance.
func (p MeteredPlan) Price(units int) (MeteredPrice, Fault) {
	if p.Status != "sealed" && p.Status != "retired" {
		return MeteredPrice{}, Conflict
	}
	if units < 0 || units > maxMeteredUnits {
		return MeteredPrice{}, Invalid
	}
	v := MeteredPrice{Flat: p.Flat, IncludedUsed: min(p.Included, units)}
	v.Excess = units - v.IncludedUsed
	charged := 0
	for _, band := range p.Bands {
		upper := min(band.Upper, v.Excess)
		v.Variable += (upper - charged) * band.Rate
		charged = upper
		if charged == v.Excess {
			break
		}
	}
	if charged < v.Excess {
		return MeteredPrice{}, "ceiling"
	}
	v.Tax = (v.Flat + v.Variable) * p.BasisPoints / 10_000
	return v, ""
}
