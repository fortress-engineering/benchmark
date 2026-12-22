package main

import (
	"network/decision"
	"network/fulfillment"
	"network/wire"
)

type salesGateway struct{ gateway }

// Only sales issues S~ instructions. Once a choice is recorded locally,
// cancel and dispatch are mutually exclusive. Their terminal conflicts
// therefore confirm an earlier lost acknowledgement of the same choice.
func (g salesGateway) send(service string, c wire.Command) decision.Code {
	c.ID = "S~" + c.ID
	_, d := g.contact(service, c)
	switch c.Op {
	case "reserve", "order":
		if d == decision.Duplicate {
			return decision.OK
		}
	case "cancel", "dispatch":
		if d == decision.Conflict {
			return decision.OK
		}
	}
	return d
}
func (g salesGateway) Reserve(id string, t fulfillment.Terms) decision.Code {
	return g.send("warehouse", wire.Command{Op: "reserve", ID: id, Site: t.Site, SKU: t.SKU, Units: t.Units})
}
func (g salesGateway) Cancel(id string) decision.Code {
	return g.send("warehouse", wire.Command{Op: "cancel", ID: id})
}
func (g salesGateway) Dispatch(id string) decision.Code {
	return g.send("warehouse", wire.Command{Op: "dispatch", ID: id})
}
func (g salesGateway) Route(id string, t fulfillment.Terms) decision.Code {
	return g.send("carrier", wire.Command{Op: "book", ID: id, Ref: t.Buyer, Site: t.Site, Units: t.Units})
}
func (g salesGateway) Delivered(id string) decision.Code {
	return g.send("carrier", wire.Command{Op: "track", ID: id})
}
func (g salesGateway) Export(id string, t fulfillment.Terms) decision.Code {
	return g.send("merchant", wire.Command{Op: "order", ID: id, SKU: t.SKU, Units: t.Units, Amount: t.Gross, Tax: t.Tax})
}
