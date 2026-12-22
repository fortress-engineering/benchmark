package main

import (
	"network/decision"
	"network/wire"
)

type plantStock struct{ gateway }

// M~ reservations cannot be cancelled or replaced. Only a prior dispatch
// can leave one terminal, and receipt and reservation IDs are independent.
func (p plantStock) Reserve(id, site, sku string, units int) decision.Code {
	_, d := p.contact("warehouse", wire.Command{Op: "reserve", ID: "M~" + id, Site: site, SKU: sku, Units: units})
	if d == decision.Duplicate {
		return decision.OK
	}
	return d
}

func (p plantStock) Dispatch(id string) decision.Code {
	_, d := p.contact("warehouse", wire.Command{Op: "dispatch", ID: "M~" + id})
	if d == decision.Conflict {
		return decision.OK
	}
	return d
}

func (p plantStock) Receive(id, site, sku string, units int) decision.Code {
	_, d := p.contact("warehouse", wire.Command{Op: "receive", ID: "M~" + id, Site: site, SKU: sku, Units: units})
	if d == decision.Duplicate {
		return decision.OK
	}
	return d
}
