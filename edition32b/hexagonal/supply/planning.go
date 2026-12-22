package supply

import "network/application"

type Plan struct {
	Site, SKU      string
	Safety, Target int
	Observation
}

type Observation struct {
	Free, Recommended, Observed int
}

func (o *Office) Plan(id, site, sku string, safety, target int) application.Status {
	if o.Plans[id] != nil {
		return application.Duplicate
	}
	if safety < 0 || target <= safety {
		return application.Invalid
	}
	for _, p := range o.Plans {
		if p.Site == site && p.SKU == sku {
			return application.Duplicate
		}
	}
	o.Plans[id] = &Plan{Site: site, SKU: sku, Safety: safety, Target: target}
	return application.OK
}

func (o *Office) Survey(id string, reader StockReader) application.Status {
	p := o.Plans[id]
	if p == nil {
		return application.Missing
	}
	s, status := reader.Observe(p.Site, p.SKU)
	if status != application.OK {
		return status
	}
	if s.Frozen {
		return "frozen"
	}
	obs := Observation{Free: s.Saleable - s.Reserved, Observed: o.Today}
	if obs.Free <= p.Safety {
		obs.Recommended = min(p.Target-obs.Free, s.Space)
	}
	p.Observation = obs
	return application.OK
}
