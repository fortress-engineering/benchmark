package host

import (
	"strconv"
	"strings"

	"network/application"
	"network/supply"
	"network/wire"
)

// The host reserves this namespace exclusively for supply. A duplicate
// identifies the same instruction after a peer commit and lost reply.
const purchasingPrefix = "P:"

func (p peers) Observe(site, sku string) (supply.Stock, application.Status) {
	r := p.call("warehouse", wire.Command{Op: "stock", Site: site, SKU: sku})
	if status := outcome(r); status != application.OK {
		return supply.Stock{}, status
	}
	fields := strings.Split(r.Rows[sku], ":")
	if len(fields) != 6 {
		return supply.Stock{}, application.Disputed
	}
	saleable, e1 := strconv.Atoi(fields[0])
	reserved, e2 := strconv.Atoi(fields[1])
	space, e3 := strconv.Atoi(fields[4])
	if e1 != nil || e2 != nil || e3 != nil || (fields[5] != "open" && fields[5] != "frozen") {
		return supply.Stock{}, application.Disputed
	}
	return supply.Stock{Saleable: saleable, Reserved: reserved, Space: space, Frozen: fields[5] == "frozen"}, application.OK
}

func (p peers) Receive(id, site, sku string, units int) application.Status {
	return outcome(p.call("warehouse", wire.Command{Op: "receive", ID: purchasingPrefix + id, Site: site, SKU: sku, Units: units}))
}

func (p peers) Payout(id string, gross int, approver string) application.Status {
	return outcome(p.call("merchant", wire.Command{Op: "payout", ID: purchasingPrefix + id, Amount: gross, Actor: approver}))
}

func (p peers) Payment(invoice string) (supply.Payment, application.Status) {
	id := purchasingPrefix + invoice
	r := p.call("merchant", wire.Command{Op: "payment", ID: id})
	if status := outcome(r); status != application.OK {
		return supply.Payment{}, status
	}
	fields := strings.Split(r.Rows[id], ":")
	if len(fields) != 9 {
		return supply.Payment{}, application.Disputed
	}
	gross, err := strconv.Atoi(fields[2])
	if err != nil {
		return supply.Payment{}, application.Disputed
	}
	return supply.Payment{Kind: fields[0], Gross: gross, Status: fields[4], Originator: fields[5]}, application.OK
}
