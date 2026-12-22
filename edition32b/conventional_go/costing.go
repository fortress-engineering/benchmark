package main

import "network/wire"

type productionCost struct {
	StandardMaterials, StandardLabor int
	Materials, Labor                 int
}

func (p *plantState) cost(j *productionJob) productionCost {
	cost := productionCost{StandardLabor: j.StandardLabor, Labor: j.ActualMinutes * p.Shifts[j.Shift].Rate}
	for _, n := range j.Needs {
		cost.StandardMaterials += n.Standard
		cost.Materials += n.Actual
	}
	return cost
}

func (p *plantState) variance(id string) wire.Result {
	j := p.Jobs[id]
	if j == nil {
		return result("missing")
	}
	if j.FinishDay == 0 {
		return result("conflict")
	}
	cost := p.cost(j)
	actual := cost.Materials + cost.Labor
	var unit, remainder, loss int
	if j.Good > 0 {
		unit, remainder = actual/j.Good, actual%j.Good
	}
	if j.Status == "waste" {
		loss = actual
	}
	return row(id, cost.StandardMaterials+cost.StandardLabor,
		cost.Materials-cost.StandardMaterials, cost.Labor-cost.StandardLabor,
		actual, unit, remainder, loss, max(0, j.FinishDay-j.Due))
}
