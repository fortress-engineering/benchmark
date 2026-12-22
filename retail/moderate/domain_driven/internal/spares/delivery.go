package spares

func (n *Network) HasDepot(site string) bool {
	_, exists := n.stock.Depots[site]
	return exists
}

func (n *Network) Requirement(key string) (Policy, Forecast, bool) {
	forecast, exists := n.stock.Forecasts[key]
	return n.stock.Policies[key], forecast, exists
}

func (n *Network) AcceptDelivery(policy Policy, bin, batch string, units, cost, expires, today int) string {
	if code := unused(n.stock.Bins, bin); code != "ok" {
		return code
	}
	if expires <= today || expires > 365000 {
		return "invalid"
	}
	return n.Inbound(policy.Site, bin, policy.SKU, batch, units, cost, expires, today, true)
}

func (n *Network) StockValue(site string) int {
	total := 0
	for _, b := range n.stock.Bins {
		if b.Site == site {
			total += b.OnHand * b.Cost
		}
	}
	return total
}
