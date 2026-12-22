package commerce

import "orders/internal/sourcing"

func (d *Desk) sourcing(c Command) string {
	w, o := c.Work, d.suppliers
	switch c.Op {
	case "vendor", "blacklist":
		if w.Role != "admin" || w.Actor == "" {
			return "forbidden"
		}
		if c.Op == "vendor" {
			return o.SetVendor(w.Key, w.Limit, w.Day)
		}
		return o.Blacklist(w.Key, w.Active)
	case "source":
		p, f, exists := d.spares.Requirement(w.Ref)
		if !exists {
			return "missing"
		}
		if !d.allowed(w.Actor, p.Site, "planner") {
			return "forbidden"
		}
		demand := sourcing.Demand{Policy: w.Ref, Version: f.Version, Need: f.Need}
		return o.Source(demand, w.Key, w.Actor, w.From, w.Version, w.Amount, d.day)
	}

	contract, exists := o.Lookup(w.Key)
	if !exists {
		return "missing"
	}
	policy, current, _ := d.spares.Requirement(contract.Policy)
	job := "buyer"
	switch c.Op {
	case "abandon":
		job = "planner"
	case "unload":
		job = "auditor"
	case "reconcile":
		job = "cashier"
	}
	if !d.allowed(w.Actor, policy.Site, job) {
		return "forbidden"
	}
	switch c.Op {
	case "award":
		return o.Award(w.Key, w.Actor, current.Version)
	case "tender":
		return o.Tender(w.Key, w.Actor, w.Ref)
	case "abandon":
		return o.Abandon(w.Key, w.Actor)
	case "unload":
		return o.Unload(w.Key, w.Actor, w.Ref, d.day, func(order sourcing.Contract) string {
			return d.spares.AcceptDelivery(policy, w.Ref, order.External, order.Units, order.Price, w.Day, d.day)
		})
	default:
		return o.Reconcile(w.Key, w.From, w.Amount)
	}
}
