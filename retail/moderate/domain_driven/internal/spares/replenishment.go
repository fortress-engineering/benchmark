package spares

type Policy struct {
	Site, SKU     string
	Floor, Target int
}
type Forecast struct{ Day, Demand, Available, Need, Version int }

func (n *Network) SetPolicy(key, site, sku string, floor, target int, listed bool) string {
	d, found := n.stock.Depots[site]
	if !found || !listed {
		return "missing"
	}
	if key == "" || floor < 0 || floor >= target || target > d.Limit {
		return "invalid"
	}
	for id, p := range n.stock.Policies {
		if id != key && p.Site == site && p.SKU == sku {
			return "duplicate"
		}
	}
	if current, ok := n.stock.Policies[key]; ok && (current.Site != site || current.SKU != sku) {
		return "conflict"
	}
	n.stock.Policies[key] = Policy{site, sku, floor, target}
	return "ok"
}

func (n *Network) Forecast(key string, window, today int) string {
	p, ok := n.stock.Policies[key]
	if !ok {
		return "missing"
	}
	if window < 1 || window > 365 {
		return "invalid"
	}
	f := Forecast{Day: today, Version: n.stock.Forecasts[key].Version + 1}
	for _, pick := range n.stock.Picks {
		if pick.Site != p.Site || pick.Status != "sent" || pick.SentDay <= today-window {
			continue
		}
		for _, l := range pick.Lines {
			if n.stock.Bins[l.Bin].SKU == p.SKU {
				f.Demand += l.Units
			}
		}
	}
	for _, b := range n.stock.Bins {
		if b.Site == p.Site && b.SKU == p.SKU && b.usable(today) {
			f.Available += b.free()
		}
	}
	for _, m := range n.stock.Moves {
		if m.Status == "transit" && m.To == p.Site && n.stock.Bins[m.Bin].SKU == p.SKU {
			f.Available += m.Units
		}
	}
	if f.Available < p.Floor {
		f.Need = max(0, p.Target-f.Available)
	}
	n.stock.Forecasts[key] = f
	return "ok"
}
