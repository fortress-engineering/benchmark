package subscription

import "network/wire"

const maxUsage = 10_000_000

type tariff struct {
	SKU, Status                           string
	Duration, Flat, Included, BasisPoints int
	Bands                                 []band
}
type band struct{ Through, Rate int }

func (s *state) catalog(c wire.Command) wire.Result {
	switch c.Op {
	case "plan":
		if s.Plans[c.ID] != nil {
			return result("duplicate")
		}
		if c.Day < 2 || c.Day > 90 || c.Amount < 1 || c.Amount > 1_000_000 ||
			c.Units < 0 || c.Units > 100_000 || c.Tax < 0 || c.Tax > 10_000 {
			return result("invalid")
		}
		s.Plans[c.ID] = &tariff{SKU: c.SKU, Status: "active", Duration: c.Day, Flat: c.Amount, Included: c.Units, BasisPoints: c.Tax}
		return result("ok")
	case "band":
		if s.BandIDs[c.ID] {
			return result("duplicate")
		}
		p := s.Plans[c.Ref]
		if p == nil {
			return result("missing")
		}
		if p.Status != "active" {
			return result("conflict")
		}
		if c.Units <= p.threshold() || c.Units > maxUsage || c.Amount < 1 || c.Amount > 10_000 {
			return result("invalid")
		}
		if len(p.Bands) >= 12 {
			return result("limit")
		}
		p.Bands = append(p.Bands, band{Through: c.Units, Rate: c.Amount})
		s.BandIDs[c.ID] = true
		return result("ok")
	}
	p := s.Plans[c.ID]
	if p == nil {
		return result("missing")
	}
	switch c.Op {
	case "seal":
		if p.Status != "active" {
			return result("conflict")
		}
		if len(p.Bands) == 0 {
			return result("empty")
		}
		p.Status = "sealed"
	case "withdraw":
		if p.Status != "sealed" {
			return result("conflict")
		}
		p.Status = "retired"
	case "price":
		if p.Status == "active" {
			return result("conflict")
		}
		if c.Units < 0 || c.Units > maxUsage {
			return result("invalid")
		}
		if !p.fits(c.Units) {
			return result("ceiling")
		}
		return p.price(c.Units).row(c.ID)
	}
	return result("ok")
}

func (p *tariff) threshold() int {
	if len(p.Bands) == 0 {
		return 0
	}
	return p.Bands[len(p.Bands)-1].Through
}
func (p *tariff) fits(units int) bool {
	return units <= maxUsage && units <= p.Included+p.threshold()
}

type price struct {
	Flat, IncludedUsed, Excess, Variable, Tax, Total int
}

// The contract specifies 64-bit platforms. Even the largest taxable
// subtotal times 10,000 basis points fits before the single floor.
func (p *tariff) price(units int) price {
	q := price{Flat: p.Flat, IncludedUsed: min(units, p.Included)}
	q.Excess = units - q.IncludedUsed
	lower := 0
	for _, b := range p.Bands {
		if lower >= q.Excess {
			break
		}
		q.Variable += (min(q.Excess, b.Through) - lower) * b.Rate
		lower = b.Through
	}
	subtotal := q.Flat + q.Variable
	q.Tax = subtotal * p.BasisPoints / 10_000
	q.Total = subtotal + q.Tax
	return q
}

func (q price) row(id string) wire.Result {
	return row(id, q.Flat, q.IncludedUsed, q.Excess, q.Variable, q.Tax, q.Total)
}
