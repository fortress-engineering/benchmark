package entity

import "orders/internal/trade"

func (i *Inventory) SetPolicy(key, site, sku string, listed bool, floor, target int) string {
	depot, found := i.stock.Depots[site]
	if !found || !listed {
		return "missing"
	}
	if key == "" || floor < 0 || floor >= target || target > depot.Limit {
		return "invalid"
	}
	for id, p := range i.stock.Policies {
		if id != key && p.Site == site && p.SKU == sku {
			return "duplicate"
		}
	}
	if p, exists := i.stock.Policies[key]; exists && (p.Site != site || p.SKU != sku) {
		return "conflict"
	}
	record(&i.stock.Policies, key, trade.Policy{Site: site, SKU: sku, Floor: floor, Target: target})
	return "ok"
}

func (i Inventory) available(site, sku string, today int) int {
	total := 0
	for _, b := range i.stock.Bins {
		if b.Site == site && b.SKU == sku && usable(b, today) {
			total += free(b)
		}
	}
	for _, m := range i.stock.Moves {
		if m.To == site && m.Status == "transit" && i.stock.Bins[m.Bin].SKU == sku {
			total += m.Units
		}
	}
	return total
}

func (i Inventory) demand(site, sku string, after int) int {
	total := 0
	for _, p := range i.stock.Picks {
		if p.Site != site || p.Status != "sent" || p.SentDay <= after {
			continue
		}
		for _, line := range p.Lines {
			if i.stock.Bins[line.Bin].SKU == sku {
				total += line.Units
			}
		}
	}
	return total
}

func (i *Inventory) Forecast(key string, window, today int) string {
	p, ok := i.stock.Policies[key]
	if !ok {
		return "missing"
	}
	if window < 1 || window > 365 {
		return "invalid"
	}
	f := trade.Forecast{Day: today, Version: i.stock.Forecasts[key].Version + 1,
		Demand: i.demand(p.Site, p.SKU, today-window), Available: i.available(p.Site, p.SKU, today)}
	if f.Available < p.Floor {
		f.Need = p.Target - f.Available
	}
	record(&i.stock.Forecasts, key, f)
	return "ok"
}
