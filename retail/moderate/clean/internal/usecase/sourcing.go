package usecase

func (b *Book) sourcing(c Command) string {
	w := c.Work
	p := &b.Office.Purchasing
	stock := b.Spares.View()
	if c.Op == "source" {
		forecast, found := stock.Forecasts[w.Ref]
		if !found {
			return "missing"
		}
		if !b.authorized(w.Actor, stock.Policies[w.Ref].Site, "planner") {
			return "forbidden"
		}
		return p.Source(w.Key, w.Ref, w.From, w.Actor, w.Version, w.Amount, b.Day, forecast)
	}
	contract, found := b.Office.View().Contracts[w.Key]
	if !found {
		return "missing"
	}
	policy := stock.Policies[contract.Policy]
	job := "buyer"
	switch c.Op {
	case "abandon":
		job = "planner"
	case "unload":
		job = "auditor"
	case "reconcile":
		job = "cashier"
	}
	if !b.authorized(w.Actor, policy.Site, job) {
		return "forbidden"
	}
	switch c.Op {
	case "award":
		return p.Award(w.Key, w.Actor, stock.Forecasts[contract.Policy].Version)
	case "tender":
		return p.Tender(w.Key, w.Actor, w.Ref)
	case "abandon":
		return p.Abandon(w.Key, w.Actor)
	case "unload":
		return p.Unload(w.Key, w.Actor, w.Ref, w.Day, b.Day, &b.Spares)
	case "reconcile":
		return p.Settle(w.Key, w.From, w.Amount)
	}
	return "unknown_operation"
}
