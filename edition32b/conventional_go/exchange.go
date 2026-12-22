package main

import (
	"math/bits"

	"network/wire"
)

type exchangeRate struct {
	Currency string
	Amount   int
}

func (s *salesState) setRate(c wire.Command) wire.Result {
	if _, exists := s.Rates[c.ID]; exists {
		return result("duplicate")
	}
	if c.Amount < 1 || c.Amount > 50000 {
		return result("invalid")
	}
	s.Rates[c.ID] = exchangeRate{Currency: c.Kind, Amount: c.Amount}
	s.Current[c.Kind] = c.ID
	return result("ok")
}

func (r exchangeRate) convert(foreign int) int {
	return roundedShare(foreign, r.Amount, 10000)
}

// Half up for nonnegative amounts. At the largest invoice, cumulative
// foreign paid times base principal can reach 2e19 before division.
func roundedShare(amount, numerator, denominator int) int {
	hi, lo := bits.Mul64(uint64(amount), uint64(numerator))
	q, r := bits.Div64(hi, lo, uint64(denominator))
	if r*2 >= uint64(denominator) {
		q++
	}
	return int(q)
}
