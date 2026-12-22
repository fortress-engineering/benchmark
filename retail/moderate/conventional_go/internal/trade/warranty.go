// Package trade declares public request and response values only.
package trade

type Input struct {
	Key, Ref, From, To, ID, Customer, SKU, Currency, Actor, Role string
	Amount, Rate, Units, Day, Limit, Version                     int
	Active                                                       bool
}
type Warranty struct {
	Order, Clerk, Agent, Status string
	Units, Until                int
}
type Service struct {
	Warranties map[string]Warranty `json:",omitempty"`
}
