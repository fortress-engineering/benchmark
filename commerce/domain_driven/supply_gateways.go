package main

import (
	"network/decision"
	"network/payables"
	"network/sourcing"
	"network/wire"
	"strconv"
	"strings"
)

func (g gateway) Availability(site, sku string) (sourcing.Availability, decision.Code) {
	rows, d := g.contact("warehouse", wire.Command{Op: "stock", Site: site, SKU: sku})
	var stock sourcing.Availability
	if d != decision.OK {
		return stock, d
	}
	fields := strings.Split(rows[sku], ":")
	if len(fields) != 6 {
		return stock, decision.Disputed
	}
	saleable, e1 := strconv.Atoi(fields[0])
	reserved, e2 := strconv.Atoi(fields[1])
	space, e3 := strconv.Atoi(fields[4])
	if e1 != nil || e2 != nil || e3 != nil {
		return stock, decision.Disputed
	}
	return sourcing.Availability{Free: saleable - reserved, Space: space, Frozen: fields[5] == "frozen"}, decision.OK
}

// Only supply issues these immutable, namespaced instructions. A duplicate
// confirms a previously committed request whose response was lost.
func (g gateway) issue(service string, c wire.Command) decision.Code {
	c.ID = "P:" + c.ID
	_, d := g.contact(service, c)
	if d == decision.Duplicate {
		return decision.OK
	}
	return d
}
func (g gateway) Receive(id, site, sku string, units int) decision.Code {
	return g.issue("warehouse", wire.Command{Op: "receive", ID: id, Site: site, SKU: sku, Units: units})
}
func (g gateway) Pay(id string, i payables.Instruction) decision.Code {
	return g.issue("merchant", wire.Command{Op: "payout", ID: id, Amount: i.Gross, Actor: i.Originator})
}
func (g gateway) Payment(id string) (payables.Evidence, decision.Code) {
	key := "P:" + id
	rows, d := g.contact("merchant", wire.Command{Op: "payment", ID: key})
	var e payables.Evidence
	if d != decision.OK {
		return e, d
	}
	f := strings.Split(rows[key], ":")
	if len(f) != 9 {
		return e, decision.Disputed
	}
	gross, err := strconv.Atoi(f[2])
	if err != nil {
		return e, decision.Disputed
	}
	e.Payout, e.Settled = f[0] == "payout", f[4] == "settled"
	e.Gross, e.Originator = gross, f[5]
	return e, decision.OK
}
