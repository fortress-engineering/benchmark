package entity

import "orders/internal/trade"

type Purchasing struct {
	vendors   map[string]trade.Vendor
	contracts map[string]trade.Contract
}

func committed(c trade.Contract) int {
	if c.Status == "approved" || c.Status == "ordered" {
		return c.Units * c.Price
	}
	return 0
}

func (p Purchasing) exposure(vendor string) int {
	sum := 0
	for _, c := range p.contracts {
		if c.Vendor == vendor {
			sum += committed(c)
		}
	}
	return sum
}

func (p *Purchasing) SetVendor(key string, limit, lead int) string {
	if key == "" || limit < 1 || limit > 1000000000 || lead < 1 || lead > 365 {
		return "invalid"
	}
	if limit < p.exposure(key) {
		return "capacity"
	}
	vendor := p.vendors[key]
	vendor.Limit, vendor.Lead = limit, lead
	record(&p.vendors, key, vendor)
	return "ok"
}

func (p Purchasing) Freeze(key string, frozen bool) string {
	vendor, ok := p.vendors[key]
	if !ok {
		return "missing"
	}
	if vendor.Frozen == frozen {
		return "conflict"
	}
	vendor.Frozen = frozen
	p.vendors[key] = vendor
	return "ok"
}

func (p *Purchasing) Source(key, policy, vendor, planner string, version, price, today int, f trade.Forecast) string {
	v, found := p.vendors[vendor]
	if !found {
		return "missing"
	}
	if v.Frozen {
		return "conflict"
	}
	if code := unused(p.contracts, key); code != "ok" {
		return code
	}
	if f.Version != version {
		return "stale"
	}
	remaining := f.Need
	for _, c := range p.contracts {
		if c.Policy == policy && c.Version == version && c.Status != "cancelled" {
			remaining -= c.Units
		}
	}
	if remaining <= 0 {
		return "capacity"
	}
	if price < 1 || price > 1000000 {
		return "invalid"
	}
	record(&p.contracts, key, trade.Contract{Policy: policy, Version: version, Vendor: vendor, Buyer: planner,
		Units: remaining, Price: price, Due: today + v.Lead, Status: "draft"})
	return "ok"
}

func (p Purchasing) Award(key, actor string, currentVersion int) string {
	c := p.contracts[key]
	if c.Status != "draft" {
		return "conflict"
	}
	if actor == c.Buyer {
		return "forbidden"
	}
	vendor := p.vendors[c.Vendor]
	if vendor.Frozen {
		return "conflict"
	}
	if c.Version != currentVersion {
		return "stale"
	}
	if c.Units*c.Price > vendor.Limit-p.exposure(c.Vendor) {
		return "capacity"
	}
	c.Status, c.Officer = "approved", actor
	p.contracts[key] = c
	return "ok"
}

func (p Purchasing) Tender(key, actor, external string) string {
	c := p.contracts[key]
	if c.Status != "approved" {
		return "conflict"
	}
	if actor != c.Officer {
		return "forbidden"
	}
	if p.vendors[c.Vendor].Frozen {
		return "conflict"
	}
	if external == "" {
		return "invalid"
	}
	for _, other := range p.contracts {
		if other.External == external {
			return "duplicate"
		}
	}
	c.Status, c.External = "ordered", external
	p.contracts[key] = c
	return "ok"
}

func (p Purchasing) Abandon(key, actor string) string {
	c := p.contracts[key]
	if c.Status != "draft" && c.Status != "approved" {
		return "conflict"
	}
	if actor != c.Buyer {
		return "forbidden"
	}
	c.Status = "cancelled"
	p.contracts[key] = c
	return "ok"
}

func (p Purchasing) Unload(key, actor, bin string, expiry, today int, inventory *Inventory) string {
	c := p.contracts[key]
	if c.Status != "ordered" {
		return "conflict"
	}
	if actor == c.Buyer || actor == c.Officer {
		return "forbidden"
	}
	if code := unused(inventory.stock.Bins, bin); code != "ok" {
		return code
	}
	if expiry <= today || expiry > 365000 {
		return "invalid"
	}
	policy := inventory.stock.Policies[c.Policy]
	// Policy identity fixes the site and listed SKU even if targets change.
	code := inventory.Receive(bin, policy.Site, policy.SKU, c.External, true, c.Units, c.Price, expiry, today)
	if code != "ok" {
		return code
	}
	c.Status, c.Bin, c.Late = "received", bin, today > c.Due
	p.contracts[key] = c
	return "ok"
}

func (p Purchasing) Settle(key, remittance string, amount int) string {
	c := p.contracts[key]
	if c.Status != "received" {
		return "conflict"
	}
	if amount != c.Price*c.Units {
		return "mismatch"
	}
	if remittance == "" {
		return "invalid"
	}
	for _, other := range p.contracts {
		if other.Vendor == c.Vendor && other.Remittance == remittance {
			return "duplicate"
		}
	}
	c.Remittance, c.Status = remittance, "settled"
	p.contracts[key] = c
	return "ok"
}
