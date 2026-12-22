package transit

import "network/group/border/internal/transit/model"

type Registry struct {
	Today     int
	Batches   map[string]*model.Batch
	Rights    map[string]*model.Right
	Carriers  map[string]*model.Carrier
	Shipments map[string]*model.Shipment
}

func New() *Registry {
	return &Registry{Today: 1, Batches: make(map[string]*model.Batch),
		Rights: make(map[string]*model.Right), Carriers: make(map[string]*model.Carrier), Shipments: make(map[string]*model.Shipment)}
}

type Delivery struct {
	Item, Status string
	Units        int
}
type Item struct {
	Declaration, SKU string
	Released         int
}
type Declaration struct{ Importer, Site, Origin string }

type Partners interface {
	Delivery(id string) (Delivery, string)
	Item(id string) (Item, string)
	Declaration(id string) (Declaration, string)
	SignShipment(id, mandate, unit, actor string, units int) string
	Reserve(id, site, sku string, units int) string
	Cancel(id string) string
	Dispatch(id string) string
}

type Control struct {
	*Registry
	Partners Partners
}

func (t Control) Advance(day int) string {
	if day <= t.Today {
		return "stale"
	}
	if day > 365000 {
		return "invalid"
	}
	t.Today = day
	return ""
}

func (t Control) Register(id, ref, sku, site string, units int) string {
	if t.Batches[id] != nil {
		return "duplicate"
	}
	for _, b := range t.Batches {
		if b.Delivery == ref && b.Status != "void" {
			return "duplicate"
		}
	}
	if units <= 0 || units > 1000000 {
		return "invalid"
	}
	d, err := t.Partners.Delivery(ref)
	if err != "" {
		return err
	}
	if d.Status != "delivered" {
		return "waiting"
	}
	if d.Units != units {
		return "mismatch"
	}
	t.Batches[id] = &model.Batch{Delivery: ref, Item: d.Item, SKU: sku, Site: site, Units: units, Status: "provisional"}
	return ""
}

func (t Control) Validate(id string) string {
	b := t.Batches[id]
	if err := b.Require("provisional"); err != "" {
		return err
	}
	item, err := t.Partners.Item(b.Item)
	if err != "" {
		return err
	}
	if item.SKU != b.SKU || item.Released < b.Units {
		return "mismatch"
	}
	b.Declaration, b.Status = item.Declaration, "checked"
	return ""
}

func (t Control) Admit(id string) string {
	b := t.Batches[id]
	if err := b.Require("checked"); err != "" {
		return err
	}
	d, err := t.Partners.Declaration(b.Declaration)
	if err != "" {
		return err
	}
	if b.Site != d.Site {
		return "mismatch"
	}
	b.Importer, b.Origin, b.Status = d.Importer, d.Origin, "available"
	return ""
}

func (t Control) Void(id string) string {
	b := t.Batches[id]
	if b == nil {
		return "missing"
	}
	if b.Status != "provisional" && b.Status != "checked" {
		return "conflict"
	}
	b.Status = "void"
	return ""
}
func (t Control) License(id, destination, sku string, expiry, units int) string {
	if t.Rights[id] != nil {
		return "duplicate"
	}
	if expiry < t.Today || expiry > 365000 || units <= 0 || units > 1000000 {
		return "invalid"
	}
	t.Rights[id] = &model.Right{Destination: destination, SKU: sku, Expiry: expiry, Quota: units, Status: "active"}
	return ""
}
func (t Control) Revoke(id string) string {
	r := t.Rights[id]
	if err := r.Active(); err != "" {
		return err
	}
	r.Status = "revoked"
	return ""
}
