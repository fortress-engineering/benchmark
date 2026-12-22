package sourcing

import "network/decision"

type Observation struct{ Free, Recommended, Observed int }
type Plan struct {
	Site, SKU      string
	Safety, Target int
	Observation
}
type Plans map[string]*Plan

func (plans Plans) Create(id, site, sku string, safety, target int) decision.Code {
	if plans[id] != nil {
		return decision.Duplicate
	}
	if safety < 0 || target <= safety {
		return decision.Invalid
	}
	for _, p := range plans {
		if p.Site == site && p.SKU == sku {
			return decision.Duplicate
		}
	}
	plans[id] = &Plan{Site: site, SKU: sku, Safety: safety, Target: target}
	return decision.OK
}

type Availability struct {
	Free, Space int
	Frozen      bool
}
type StockReader interface {
	Availability(site, sku string) (Availability, decision.Code)
}

func (p *Plan) Survey(today int, warehouse StockReader) decision.Code {
	if p == nil {
		return decision.Missing
	}
	stock, d := warehouse.Availability(p.Site, p.SKU)
	if d != decision.OK {
		return d
	}
	if stock.Frozen {
		return "frozen"
	}
	p.Observation = Observation{Free: stock.Free, Observed: today}
	if stock.Free <= p.Safety {
		p.Recommended = min(p.Target-stock.Free, stock.Space)
	}
	return decision.OK
}

func (p *Plan) reserve(units, deadline, today int) decision.Code {
	if p == nil {
		return decision.Missing
	}
	if p.Observed != today {
		return "stale"
	}
	if units <= 0 || units > p.Recommended || deadline <= today {
		return decision.Invalid
	}
	p.Recommended -= units
	return decision.OK
}
