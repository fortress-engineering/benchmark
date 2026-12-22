package main

import (
	"network/decision"
	"network/wire"
	"strconv"
	"strings"
)

type rentalGateway struct{ gateway }

func (g rentalGateway) Standing(buyer string) (bool, int, decision.Code) {
	rows, d := g.contact("sales", wire.Command{Op: "account", ID: buyer})
	if d != decision.OK {
		return false, 0, d
	}
	fields := strings.Split(rows[buyer], ":")
	if len(fields) != 7 {
		return false, 0, decision.Disputed
	}
	due, err := strconv.Atoi(fields[5])
	if err != nil {
		return false, 0, decision.Disputed
	}
	return fields[3] == "active", due, decision.OK
}

func (g rentalGateway) Fund(id string, amount int) decision.Code {
	_, d := g.contact("merchant", wire.Command{Op: "fund", ID: "L~" + id, Amount: amount})
	if d == decision.Duplicate {
		return decision.OK
	}
	return d
}

// Each private reservation can only be dispatched by its owner, never cancelled.
// This makes a terminal reservation conclusive after a lost dispatch reply.
type rentalStock struct {
	gateway
	prefix string
}

func (g rentalGateway) stock() rentalStock { return rentalStock{g.gateway, "L~"} }
func (g rentalGateway) parts() rentalStock { return rentalStock{g.gateway, "L~P~"} }

func (g rentalStock) Reserve(id, site, sku string, units int) decision.Code {
	_, d := g.contact("warehouse", wire.Command{Op: "reserve", ID: g.prefix + id, Site: site, SKU: sku, Units: units})
	if d == decision.Duplicate {
		return decision.OK
	}
	return d
}

func (g rentalStock) Dispatch(id string) decision.Code {
	_, d := g.contact("warehouse", wire.Command{Op: "dispatch", ID: g.prefix + id})
	if d == decision.Conflict {
		return decision.OK
	}
	return d
}
