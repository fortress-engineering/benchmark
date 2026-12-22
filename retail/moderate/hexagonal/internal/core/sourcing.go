package core

import "orders/internal/trade"

type Sourcing interface {
	SaveVendor(string, trade.Vendor)
	SaveContract(string, trade.Contract)
	Unload(string, trade.Contract, trade.Bin)
}

func commitment(c trade.Contract) int {
	if c.Status == "approved" || c.Status == "ordered" {
		return c.Units * c.Price
	}
	return 0
}

func encumbered(d State, vendor string) int {
	value := 0
	for _, c := range d.Contracts {
		if c.Vendor == vendor {
			value += commitment(c)
		}
	}
	return value
}

func vendorTerms(out Sourcing, op string, w trade.Input, d State) string {
	if w.Role != "admin" || w.Actor == "" {
		return "forbidden"
	}
	v, exists := d.Vendors[w.Key]
	if op == "vendor" {
		if w.Key == "" || w.Limit < 1 || w.Limit > 1_000_000_000 || w.Day < 1 || w.Day > 365 {
			return "invalid"
		}
		if w.Limit < encumbered(d, w.Key) {
			return "capacity"
		}
		v.Limit, v.Lead = w.Limit, w.Day
	} else {
		if !exists {
			return "missing"
		}
		if w.Active == v.Frozen {
			return "conflict"
		}
		v.Frozen = w.Active
	}
	out.SaveVendor(w.Key, v)
	return "ok"
}

func source(out Sourcing, w trade.Input, d State) string {
	f, exists := d.Forecasts[w.Ref]
	if !exists {
		return "missing"
	}
	if !authorized(d, w.Actor, d.Policies[w.Ref].Site, "planner") {
		return "forbidden"
	}
	v, exists := d.Vendors[w.From]
	if !exists {
		return "missing"
	}
	if v.Frozen {
		return "conflict"
	}
	if code := fresh(d.Contracts, w.Key); code != "" {
		return code
	}
	if w.Version != f.Version {
		return "stale"
	}
	remaining := f.Need
	for _, c := range d.Contracts {
		if c.Policy == w.Ref && c.Version == w.Version && c.Status != "cancelled" {
			remaining -= c.Units
		}
	}
	if remaining <= 0 {
		return "capacity"
	}
	if w.Amount < 1 || w.Amount > 1_000_000 {
		return "invalid"
	}
	out.SaveContract(w.Key, trade.Contract{
		Policy: w.Ref, Vendor: w.From, Buyer: w.Actor, Version: w.Version, Units: remaining,
		Price: w.Amount, Due: d.Day + v.Lead, Status: "draft",
	})
	return "ok"
}

func procureSpares(out Sourcing, op string, w trade.Input, d State) string {
	if op == "source" {
		return source(out, w, d)
	}
	c, exists := d.Contracts[w.Key]
	if !exists {
		return "missing"
	}
	p := d.Policies[c.Policy]
	job := map[string]string{"award": "buyer", "tender": "buyer", "abandon": "planner", "unload": "auditor", "reconcile": "cashier"}[op]
	if !authorized(d, w.Actor, p.Site, job) {
		return "forbidden"
	}
	v := d.Vendors[c.Vendor]
	switch op {
	case "award":
		if c.Status != "draft" {
			return "conflict"
		}
		if w.Actor == c.Buyer {
			return "forbidden"
		}
		if v.Frozen {
			return "conflict"
		}
		if d.Forecasts[c.Policy].Version != c.Version {
			return "stale"
		}
		if c.Units*c.Price > v.Limit-encumbered(d, c.Vendor) {
			return "capacity"
		}
		c.Officer, c.Status = w.Actor, "approved"
	case "tender":
		if c.Status != "approved" {
			return "conflict"
		}
		if w.Actor != c.Officer {
			return "forbidden"
		}
		if v.Frozen {
			return "conflict"
		}
		if w.Ref == "" {
			return "invalid"
		}
		for _, prev := range d.Contracts {
			if prev.External == w.Ref {
				return "duplicate"
			}
		}
		c.External, c.Status = w.Ref, "ordered"
	case "abandon":
		if c.Status != "draft" && c.Status != "approved" {
			return "conflict"
		}
		if w.Actor != c.Buyer {
			return "forbidden"
		}
		c.Status = "cancelled"
	case "unload":
		if c.Status != "ordered" {
			return "conflict"
		}
		if w.Actor == c.Buyer || w.Actor == c.Officer {
			return "forbidden"
		}
		if code := fresh(d.Bins, w.Ref); code != "" {
			return code
		}
		if w.Day <= d.Day || w.Day > 365000 {
			return "invalid"
		}
		if d.Depots[p.Site].Paused {
			return "conflict"
		}
		if room(d, p.Site) < c.Units {
			return "capacity"
		}
		c.Bin, c.Status, c.Late = w.Ref, "received", d.Day > c.Due
		out.Unload(w.Key, c, trade.Bin{SKU: p.SKU, Site: p.Site, Batch: c.External, Cost: c.Price, OnHand: c.Units, Expires: w.Day})
		return "ok"
	case "reconcile":
		if c.Status != "received" {
			return "conflict"
		}
		if w.Amount != c.Units*c.Price {
			return "mismatch"
		}
		if w.From == "" {
			return "invalid"
		}
		for _, prev := range d.Contracts {
			if prev.Vendor == c.Vendor && prev.Remittance == w.From {
				return "duplicate"
			}
		}
		c.Remittance, c.Status = w.From, "settled"
	}
	out.SaveContract(w.Key, c)
	return "ok"
}
