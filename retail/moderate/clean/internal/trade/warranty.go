// Package trade contains business record values and the Work input.
package trade

type Input struct {
	Key, Ref, From, To, ID, Customer, SKU, Currency, Actor, Role string
	Amount, Rate, Units, Day, Limit, Version                     int
	Active                                                       bool
}
