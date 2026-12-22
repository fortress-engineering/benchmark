// Package transit accounts for distribution rights independently of stock.
// One invocation works on a private ledger. Blank outcome means success.
package transit

type Ledger struct {
	Today     int
	Batches   map[string]*Batch
	Rights    map[string]*Right
	Carriers  map[string]*Carrier
	Shipments map[string]*Shipment
}

func New() *Ledger {
	return &Ledger{Today: 1, Batches: make(map[string]*Batch), Rights: make(map[string]*Right),
		Carriers: make(map[string]*Carrier), Shipments: make(map[string]*Shipment)}
}

// CustomsEvidence supplies the separate observations used at each admission step.
type CustomsEvidence interface {
	Delivery(id string) (item string, units int, status, failure string)
	Item(id string) (declaration, sku string, released int, failure string)
	Declaration(id string) (importer, site, origin, failure string)
}

type Batch struct {
	Delivery, Item, SKU, Site, Status, Declaration, Importer, Origin string
	Units, Held, Sent                                                int
}

type Right struct {
	Destination, SKU, Status  string
	Expiry, Quota, Held, Sent int
}

func positive(n int) bool { return n >= 1 && n <= 1000000 }

func (l *Ledger) Advance(day int) string {
	if day <= l.Today {
		return "stale"
	}
	if day > 365000 {
		return "invalid"
	}
	l.Today = day
	return ""
}

func (l *Ledger) Register(id, delivery, sku, site string, units int, customs CustomsEvidence) string {
	if l.Batches[id] != nil {
		return "duplicate"
	}
	for _, b := range l.Batches {
		if b.Delivery == delivery && b.Status != "void" {
			return "duplicate"
		}
	}
	if !positive(units) {
		return "invalid"
	}
	item, quantity, status, failure := customs.Delivery(delivery)
	if failure != "" {
		return failure
	}
	if status != "delivered" {
		return "waiting"
	}
	if quantity != units {
		return "mismatch"
	}
	l.Batches[id] = &Batch{Delivery: delivery, Item: item, SKU: sku, Site: site, Units: units, Status: "provisional"}
	return ""
}

func (l *Ledger) Validate(id string, customs CustomsEvidence) string {
	b := l.Batches[id]
	if b == nil {
		return "missing"
	}
	if b.Status != "provisional" {
		return "conflict"
	}
	declaration, sku, released, failure := customs.Item(b.Item)
	if failure != "" {
		return failure
	}
	if sku != b.SKU || released < b.Units {
		return "mismatch"
	}
	b.Declaration, b.Status = declaration, "checked"
	return ""
}

func (l *Ledger) Admit(id string, customs CustomsEvidence) string {
	b := l.Batches[id]
	if b == nil {
		return "missing"
	}
	if b.Status != "checked" {
		return "conflict"
	}
	importer, site, origin, failure := customs.Declaration(b.Declaration)
	if failure != "" {
		return failure
	}
	if site != b.Site {
		return "mismatch"
	}
	b.Importer, b.Origin, b.Status = importer, origin, "available"
	return ""
}

func (l *Ledger) Void(id string) string {
	b := l.Batches[id]
	if b == nil {
		return "missing"
	}
	if b.Status != "provisional" && b.Status != "checked" {
		return "conflict"
	}
	b.Status = "void"
	return ""
}

func (l *Ledger) License(id, destination, sku string, expiry, quota int) string {
	if l.Rights[id] != nil {
		return "duplicate"
	}
	if expiry < l.Today || expiry > 365000 || !positive(quota) {
		return "invalid"
	}
	l.Rights[id] = &Right{Destination: destination, SKU: sku, Expiry: expiry, Quota: quota, Status: "active"}
	return ""
}

func (l *Ledger) Revoke(id string) string {
	r := l.Rights[id]
	if r == nil {
		return "missing"
	}
	if r.Status != "active" {
		return "conflict"
	}
	r.Status = "revoked"
	return ""
}
