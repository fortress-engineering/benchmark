package main

import (
	"network/decision"
	"network/warranty"
	"network/wire"
	"strconv"
	"strings"
)

type serviceGateway struct{ gateway }

func (g serviceGateway) Entitlement(order string) (warranty.Entitlement, decision.Code) {
	rows, d := g.contact("merchant", wire.Command{Op: "entitlement", ID: order})
	if d != decision.OK {
		return warranty.Entitlement{}, d
	}
	fields := strings.Split(rows[order], ":")
	if len(fields) != 5 {
		return warranty.Entitlement{}, decision.Disputed
	}
	remaining, err := strconv.Atoi(fields[2])
	if err != nil {
		return warranty.Entitlement{}, decision.Disputed
	}
	return warranty.Entitlement{SKU: fields[0], Remaining: remaining}, decision.OK
}

// Only this authority writes R~ reservations and it never cancels.
// A duplicate reservation or terminal dispatch confirms a lost reply.
func (g serviceGateway) Reserve(id, site, sku string, units int) decision.Code {
	_, d := g.contact("warehouse", wire.Command{Op: "reserve", ID: "R~" + id, Site: site, SKU: sku, Units: units})
	if d == decision.Duplicate {
		return decision.OK
	}
	return d
}
func (g serviceGateway) Dispatch(id string) decision.Code {
	_, d := g.contact("warehouse", wire.Command{Op: "dispatch", ID: "R~" + id})
	if d == decision.Conflict {
		return decision.OK
	}
	return d
}
func (g serviceGateway) Book(id, device, site string) decision.Code {
	_, d := g.contact("carrier", wire.Command{Op: "book", ID: "R~" + id, Ref: device, Site: site, Units: 1})
	return d
}
func (g serviceGateway) Delivered(id string) decision.Code {
	return g.Track("R~" + id)
}
