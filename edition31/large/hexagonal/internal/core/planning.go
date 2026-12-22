package core

import "orders/internal/trade"

type Planning interface {
	SetPolicy(string, trade.Policy)
	SaveForecast(string, trade.Forecast)
}

func replenish(out Planning, op string, w trade.Input, d State) string {
	policy, found := d.Policies[w.Key]
	if op == "policy" {
		site, exists := d.Depots[w.From]
		if !exists {
			return "missing"
		}
		if _, listed := d.Products[w.SKU]; !listed {
			return "missing"
		}
		if w.Key == "" || w.Units < 0 || w.Units >= w.Limit || w.Limit > site.Limit {
			return "invalid"
		}
		for key, existing := range d.Policies {
			if key != w.Key && existing.Site == w.From && existing.SKU == w.SKU {
				return "duplicate"
			}
		}
		if found && (policy.Site != w.From || policy.SKU != w.SKU) {
			return "conflict"
		}
		out.SetPolicy(w.Key, trade.Policy{Site: w.From, SKU: w.SKU, Floor: w.Units, Target: w.Limit})
		return "ok"
	}
	if !found {
		return "missing"
	}
	if w.Day < 1 || w.Day > 365 {
		return "invalid"
	}
	f := trade.Forecast{Day: d.Day, Version: d.Forecasts[w.Key].Version + 1}
	for _, p := range d.Picks {
		if p.Site != policy.Site || p.Status != "sent" || p.SentDay <= d.Day-w.Day {
			continue
		}
		for _, l := range p.Lines {
			if d.Bins[l.Bin].SKU == policy.SKU {
				f.Demand += l.Units
			}
		}
	}
	for _, b := range d.Bins {
		if b.Site == policy.Site && b.SKU == policy.SKU && usable(b, d.Day) {
			f.Available += free(b)
		}
	}
	for _, m := range d.Moves {
		if m.Status == "transit" && m.To == policy.Site && d.Bins[m.Bin].SKU == policy.SKU {
			f.Available += m.Units
		}
	}
	if f.Available < policy.Floor {
		f.Need = policy.Target - f.Available
	}
	out.SaveForecast(w.Key, f)
	return "ok"
}
