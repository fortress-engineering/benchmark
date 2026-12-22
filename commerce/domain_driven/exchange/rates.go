// Package exchange records immutable quotes of base cents per 10000 foreign cents.
package exchange

import (
	"math/bits"
	"network/decision"
)

type Rate struct {
	ID, Currency string
	Value        int
}
type Market struct {
	Rates   map[string]Rate
	Current map[string]string
}

func New() Market { return Market{map[string]Rate{}, map[string]string{}} }
func (m Market) Publish(id, currency string, value int) decision.Code {
	if _, exists := m.Rates[id]; exists {
		return decision.Duplicate
	}
	if value < 1 || value > 50000 {
		return decision.Invalid
	}
	m.Rates[id] = Rate{id, currency, value}
	m.Current[currency] = id
	return decision.OK
}
func (m Market) Spot(currency string) Rate { return m.Rates[m.Current[currency]] }
func (r Rate) Convert(foreign int) int     { return Share(foreign, r.Value, 10000) }

// Share rounds a nonnegative fraction half up. At maximum tax and FX,
// 10 billion base cents times 2 billion foreign cents exceeds uint64.
// Keep the entire product until division. The quotient fits in int.
func Share(amount, numerator, denominator int) int {
	hi, lo := bits.Mul64(uint64(amount), uint64(numerator))
	q, r := bits.Div64(hi, lo, uint64(denominator))
	if 2*r >= uint64(denominator) {
		q++
	}
	return int(q)
}
