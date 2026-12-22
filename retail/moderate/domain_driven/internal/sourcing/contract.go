package sourcing

// The desk resolves a contract's policy and verifies the site grant before
// any lifecycle transition. Officer and buyer constraints remain local.
func (o *Office) Award(key, actor string, version int) string {
	c := o.contracts[key]
	if c.Status != "draft" {
		return "conflict"
	}
	if actor == c.Buyer {
		return "forbidden"
	}
	v := o.vendors[c.Vendor]
	if v.Frozen {
		return "conflict"
	}
	if version != c.Version {
		return "stale"
	}
	if c.amount() > v.Limit-o.outstanding(c.Vendor) {
		return "capacity"
	}
	c.Status, c.Officer = "approved", actor
	o.contracts[key] = c
	return "ok"
}

func (o *Office) Tender(key, actor, external string) string {
	c := o.contracts[key]
	if c.Status != "approved" {
		return "conflict"
	}
	if actor != c.Officer {
		return "forbidden"
	}
	if o.vendors[c.Vendor].Frozen {
		return "conflict"
	}
	if external == "" {
		return "invalid"
	}
	for _, other := range o.contracts {
		if other.External == external {
			return "duplicate"
		}
	}
	c.Status, c.External = "ordered", external
	o.contracts[key] = c
	return "ok"
}

func (o *Office) Abandon(key, actor string) string {
	c := o.contracts[key]
	if c.Status != "draft" && c.Status != "approved" {
		return "conflict"
	}
	if actor != c.Buyer {
		return "forbidden"
	}
	c.Status = "cancelled"
	o.contracts[key] = c
	return "ok"
}

func (o *Office) Unload(key, actor, bin string, today int, receive func(Contract) string) string {
	c := o.contracts[key]
	if c.Status != "ordered" {
		return "conflict"
	}
	if actor == c.Buyer || actor == c.Officer {
		return "forbidden"
	}
	if code := receive(c); code != "ok" {
		return code
	}
	c.Status, c.Bin, c.Late = "received", bin, today > c.Due
	o.contracts[key] = c
	return "ok"
}

func (o *Office) Reconcile(key, reference string, amount int) string {
	c := o.contracts[key]
	if c.Status != "received" {
		return "conflict"
	}
	if amount != c.amount() {
		return "mismatch"
	}
	if reference == "" {
		return "invalid"
	}
	for _, other := range o.contracts {
		if other.Vendor == c.Vendor && other.Remittance == reference {
			return "duplicate"
		}
	}
	c.Status, c.Remittance = "settled", reference
	o.contracts[key] = c
	return "ok"
}
