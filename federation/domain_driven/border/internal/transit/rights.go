package transit

type batch struct {
	Delivery, Item, SKU, Site             string
	Units                                 int
	Status, Declaration, Importer, Origin string
	Usage                                 allocation
}

type license struct {
	Destination, SKU string
	Expiry, Quota    int
	Status           string
	Usage            allocation
}

// Delivery registration claims the entire release even before its site and
// classification are verified. A void batch remains readable for audit.
func (r register) registerDelivery(id, ref, sku, site string, units int, customs deliverySource) string {
	if r.Batches[id] != nil {
		return "duplicate"
	}
	for _, b := range r.Batches {
		if b.Status != "void" && b.Delivery == ref {
			return "duplicate"
		}
	}
	if !positive(units) {
		return "invalid"
	}
	received, err := customs.delivery(ref)
	if err != "" {
		return err
	}
	if !received.delivered {
		return "waiting"
	}
	if received.units != units {
		return "mismatch"
	}
	r.Batches[id] = &batch{Delivery: ref, Item: received.item, SKU: sku, Site: site, Units: units, Status: "provisional"}
	return ""
}

func (b *batch) validate(customs deliverySource) string {
	if b == nil {
		return "missing"
	}
	if b.Status != "provisional" {
		return "conflict"
	}
	item, err := customs.item(b.Item)
	if err != "" {
		return err
	}
	if item.sku != b.SKU || item.released < b.Units {
		return "mismatch"
	}
	b.Status, b.Declaration = "checked", item.declaration
	return ""
}

func (b *batch) admit(customs deliverySource) string {
	if b == nil {
		return "missing"
	}
	if b.Status != "checked" {
		return "conflict"
	}
	entry, err := customs.declaration(b.Declaration)
	if err != "" {
		return err
	}
	if entry.site != b.Site {
		return "mismatch"
	}
	b.Status, b.Importer, b.Origin = "available", entry.importer, entry.origin
	return ""
}

func (b *batch) void() string {
	if b == nil {
		return "missing"
	}
	if b.Status != "provisional" && b.Status != "checked" {
		return "conflict"
	}
	b.Status = "void"
	return ""
}

func (r register) issue(id, destination, sku string, expiry, quota int) string {
	if r.Licenses[id] != nil {
		return "duplicate"
	}
	if expiry < r.Today || expiry > 365000 || !positive(quota) {
		return "invalid"
	}
	r.Licenses[id] = &license{Destination: destination, SKU: sku, Expiry: expiry, Quota: quota, Status: "active"}
	return ""
}

func (l *license) revoke() string {
	if l == nil {
		return "missing"
	}
	if l.Status != "active" {
		return "conflict"
	}
	l.Status = "revoked"
	return ""
}

type allocation struct{ Held, Sent int }

func (a allocation) committed() int { return a.Held + a.Sent }

// A shipment consumes two independent rights in lockstep. Physical stock
// reservation happens separately, after authorization.
type rights struct {
	batch   *batch
	license *license
}

func (p rights) hold(units, today int) string {
	b, l := p.batch, p.license
	if b == nil {
		return "missing"
	}
	if b.Status != "available" {
		return "conflict"
	}
	if l == nil {
		return "missing"
	}
	if l.Status != "active" {
		return "conflict"
	}
	if b.SKU != l.SKU {
		return "mismatch"
	}
	if b.Origin == l.Destination {
		return "domestic"
	}
	if l.Expiry < today {
		return "expired"
	}
	if !positive(units) {
		return "invalid"
	}
	if units > b.Units-b.Usage.committed() {
		return "shortage"
	}
	if units > l.Quota-l.Usage.committed() {
		return "quota"
	}
	b.Usage.Held += units
	l.Usage.Held += units
	return ""
}

func (p rights) release(units int) {
	if p.batch.Usage.Held < units || p.license.Usage.Held < units {
		panic("inconsistent distribution holds")
	}
	p.batch.Usage.Held -= units
	p.license.Usage.Held -= units
}

func (p rights) send(units int) {
	p.release(units)
	p.batch.Usage.Sent += units
	p.license.Usage.Sent += units
}
