package main

import (
	"fmt"
	"network/wire"
)

// The receipt acknowledges the whole batch, even if some goods have
// already left the warehouse by the time the plant gets the reply.
func (j *productionJob) stocked() int {
	if j.Status == "stocked" {
		return j.Good
	}
	return 0
}

func (p *plantState) trace(c wire.Command) wire.Result {
	rows := make(map[string]string)
	if c.Op == "sources" {
		j := p.Jobs[c.ID]
		if j == nil {
			return result("missing")
		}
		for id, m := range p.Slips {
			if m.Job == c.ID && m.Status == "consumed" {
				rows[id] = fmt.Sprintf("%s:%s:%d", m.Lot, j.Needs[m.Ingredient].SKU, m.Units)
			}
		}
	} else {
		quantities := make(map[string]int)
		for _, m := range p.Slips {
			if m.Lot == c.ID && m.Status == "consumed" {
				quantities[m.Job] += m.Units
			}
		}
		for id, units := range quantities {
			j := p.Jobs[id]
			rows[id] = fmt.Sprintf("%s:%d:%s:%d:%d", p.Recipes[j.Recipe].SKU, units, j.Status, j.Good, j.stocked())
		}
	}
	return wire.Result{Code: "ok", Rows: rows}
}
