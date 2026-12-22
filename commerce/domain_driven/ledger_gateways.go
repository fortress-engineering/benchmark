package main

import (
	"network/decision"
	"network/wire"
	"strconv"
	"strings"
)

type ledgerGateway struct{ gateway }

// Value translates full peer projections into original recognition amounts.
func (g ledgerGateway) Value(kind, ref string) (int, decision.Code) {
	var authority, op string
	var width, index int
	switch kind {
	case "build":
		authority, op, width, index = "plant", "entry", 7, 5
	case "sale":
		authority, op, width, index = "sales", "receivable", 9, 3
	case "service":
		authority, op, width, index = "service", "invoice", 6, 0
	case "payout", "refund":
		authority, op, width, index = "merchant", "payment", 9, 2
	default:
		return 0, decision.Invalid
	}
	rows, d := g.contact(authority, wire.Command{Op: op, ID: ref})
	if d != decision.OK {
		return 0, d
	}
	fields := strings.Split(rows[ref], ":")
	if len(fields) != width {
		return 0, decision.Disputed
	}
	if authority == "merchant" {
		if fields[0] != kind {
			return 0, "mismatch"
		}
		if fields[4] != "settled" && fields[4] != "reversed" {
			return 0, decision.Waiting
		}
	}
	value, err := strconv.Atoi(fields[index])
	if err != nil {
		return 0, decision.Disputed
	}
	if kind == "build" {
		labor, err := strconv.Atoi(fields[6])
		if err != nil {
			return 0, decision.Disputed
		}
		value += labor
	}
	return value, decision.OK
}
