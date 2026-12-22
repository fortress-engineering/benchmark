package main

import (
	"network/counting"
	"network/decision"
	"network/wire"
	"strconv"
	"strings"
)

type countStock struct{ gateway }

func (g countStock) Observe(site, sku string) (counting.Baseline, decision.Code) {
	rows, d := g.contact("warehouse", wire.Command{Op: "stock", Site: site, SKU: sku})
	if d != decision.OK {
		return counting.Baseline{}, d
	}
	fields := strings.Split(rows[sku], ":")
	if len(fields) != 6 {
		return counting.Baseline{}, decision.Disputed
	}
	if fields[5] != "open" {
		return counting.Baseline{}, "frozen"
	}
	before, e1 := strconv.Atoi(fields[0])
	reserved, e2 := strconv.Atoi(fields[1])
	if e1 != nil || e2 != nil {
		return counting.Baseline{}, decision.Disputed
	}
	return counting.Baseline{Before: before, Reserved: reserved}, decision.OK
}

func (g countStock) Adjust(a counting.Correction) decision.Code {
	_, d := g.contact("warehouse", wire.Command{Op: "adjust", ID: a.Sheet, Site: a.Site, SKU: a.SKU, Units: a.Actual, Amount: a.Before, Tax: a.Reserved, Actor: a.Supervisor})
	return d
}
