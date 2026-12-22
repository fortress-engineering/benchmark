// Package sourcing governs replenishment commitments against forecast
// revisions and vendor credit. It is distinct from retail purchasing.
package sourcing

import "maps"

type Vendor struct {
	Limit, Lead int
	Frozen      bool
}
type Contract struct {
	Policy, Vendor, Buyer, Officer, External, Bin, Remittance, Status string
	Version, Units, Price, Due                                        int
	Late                                                              bool
}

type Office struct {
	vendors   map[string]Vendor
	contracts map[string]Contract
}

func Open() *Office {
	return &Office{make(map[string]Vendor), make(map[string]Contract)}
}

func (o *Office) Snapshot() (map[string]Vendor, map[string]Contract) {
	return maps.Clone(o.vendors), maps.Clone(o.contracts)
}

func (o *Office) Lookup(key string) (Contract, bool) {
	c, ok := o.contracts[key]
	return c, ok
}

func (c Contract) amount() int     { return c.Units * c.Price }
func (c Contract) committed() bool { return c.Status == "approved" || c.Status == "ordered" }

func (o *Office) outstanding(vendor string) int {
	total := 0
	for _, c := range o.contracts {
		if c.Vendor == vendor && c.committed() {
			total += c.amount()
		}
	}
	return total
}

func (o *Office) Committed(atSite func(policy string) bool) int {
	total := 0
	for _, c := range o.contracts {
		if c.committed() && atSite(c.Policy) {
			total += c.amount()
		}
	}
	return total
}

func (o *Office) SetVendor(key string, limit, lead int) string {
	if key == "" || limit < 1 || limit > 1_000_000_000 || lead < 1 || lead > 365 {
		return "invalid"
	}
	if limit < o.outstanding(key) {
		return "capacity"
	}
	o.vendors[key] = Vendor{limit, lead, o.vendors[key].Frozen}
	return "ok"
}

func (o *Office) Blacklist(key string, frozen bool) string {
	v, ok := o.vendors[key]
	if !ok {
		return "missing"
	}
	if v.Frozen == frozen {
		return "conflict"
	}
	v.Frozen = frozen
	o.vendors[key] = v
	return "ok"
}

type Demand struct {
	Policy        string
	Version, Need int
}

func (o *Office) Source(d Demand, key, buyer, vendor string, version, price, today int) string {
	v, exists := o.vendors[vendor]
	if !exists {
		return "missing"
	}
	if v.Frozen {
		return "conflict"
	}
	if key == "" {
		return "invalid"
	}
	if _, taken := o.contracts[key]; taken {
		return "duplicate"
	}
	if version != d.Version {
		return "stale"
	}
	remaining := d.Need
	for _, c := range o.contracts {
		if c.Policy == d.Policy && c.Version == version && c.Status != "cancelled" {
			remaining -= c.Units
		}
	}
	if remaining <= 0 {
		return "capacity"
	}
	if price < 1 || price > 1_000_000 {
		return "invalid"
	}
	o.contracts[key] = Contract{Policy: d.Policy, Version: version, Vendor: vendor, Buyer: buyer,
		Price: price, Units: remaining, Due: today + v.Lead, Status: "draft"}
	return "ok"
}
