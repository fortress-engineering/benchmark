package main

import (
	"network/decision"
	"network/wire"
)

type fleetStock struct{ gateway }

// Wire gives fleet exclusive use of W~ identities. With cancellation
// forbidden after commitment, only our dispatch can terminate a hold.
func (s fleetStock) place(op, id, site, sku string, units int) decision.Code {
	_, d := s.contact("warehouse", wire.Command{Op: op, ID: "W~" + id, Site: site, SKU: sku, Units: units})
	if d == decision.Duplicate {
		return decision.OK
	}
	return d
}
func (s fleetStock) Reserve(id, site, sku string, units int) decision.Code {
	return s.place("reserve", id, site, sku, units)
}
func (s fleetStock) Dispatch(id string) decision.Code {
	_, d := s.contact("warehouse", wire.Command{Op: "dispatch", ID: "W~" + id})
	if d == decision.Conflict {
		return decision.OK
	}
	return d
}
func (s fleetStock) Receive(id, site, sku string, units int) decision.Code {
	return s.place("receive", id, site, sku, units)
}
