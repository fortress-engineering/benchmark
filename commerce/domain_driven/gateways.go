package main

import (
	"network/decision"
	"network/returns"
	"network/shipping"
	"network/treasury"
	"network/wire"
	"strconv"
	"strings"
)

type gateway struct{ call wire.Call }

func (g gateway) contact(service string, c wire.Command) (map[string]string, decision.Code) {
	r := g.call(service, c)
	switch r.Code {
	case "offline", "lost":
		return nil, "deferred"
	default:
		return r.Rows, decision.Code(r.Code)
	}
}

func (g gateway) Dock(id string, claim returns.Claim) decision.Code {
	_, d := g.contact("warehouse", wire.Command{Op: "dock", ID: id, Ref: claim.Order, Site: claim.Site, SKU: claim.SKU, Units: claim.Units})
	return d
}

func (g gateway) Inspect(id string) (returns.Inspection, decision.Code) {
	rows, d := g.contact("warehouse", wire.Command{Op: "receipt", ID: id})
	if d != decision.OK {
		return returns.Inspection{}, d
	}
	parts := strings.Split(rows[id], ":")
	if len(parts) != 6 {
		return returns.Inspection{}, decision.Disputed
	}
	units, err := strconv.Atoi(parts[3])
	if err != nil {
		return returns.Inspection{}, decision.Disputed
	}
	return returns.Inspection{Order: parts[0], Site: parts[1], SKU: parts[2], Units: units, Disposition: parts[4], Inspector: parts[5]}, decision.OK
}

func (g gateway) Book(id string, p shipping.Parcel) decision.Code {
	_, d := g.contact("carrier", wire.Command{Op: "book", ID: id, Ref: p.Return, Site: p.Site, Units: p.Units})
	return d
}

func (g gateway) Track(id string) decision.Code {
	_, d := g.contact("carrier", wire.Command{Op: "track", ID: id})
	return d
}

func (g gateway) Confirm(i treasury.Instruction, inquiry bool) decision.Code {
	op := "send"
	if inquiry {
		op = "reconcile"
	}
	_, d := g.contact("bank", wire.Command{Op: op, ID: i.ID, Kind: i.Kind, Amount: i.Amount})
	return d
}
