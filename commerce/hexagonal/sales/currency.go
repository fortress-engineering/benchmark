package sales

import "network/application"

type Rate struct {
	Currency string
	Value    int
}

func (o *Office) Rate(id, currency string, value int) application.Status {
	if o.Rates[id] != nil {
		return application.Duplicate
	}
	if value < 1 || value > 50000 {
		return application.Invalid
	}
	o.Rates[id] = &Rate{Currency: currency, Value: value}
	o.Current[currency] = id
	return application.OK
}

// Divide first because the product of invoice base and cumulative foreign
// payment can exceed int64. The remaining product fits even for the
// largest invoice (foreign gross squared is at most 4e18).
func fraction(value, numerator, denominator int) int {
	whole, remainder := value/denominator, value%denominator
	return whole*numerator + (remainder*numerator+denominator/2)/denominator
}

func (r *Rate) Convert(foreign int) int {
	return fraction(foreign, r.Value, 10000)
}
