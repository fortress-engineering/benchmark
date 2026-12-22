package customs

type Delivery struct {
	Item, Status string
	Units        int
}

type ReceivingDock interface {
	Receive(id, site, sku string, units int) string
}

func (r *Register) Permit(id, item string, units int) string {
	if r.Deliveries[id] != nil {
		return "duplicate"
	}
	i := r.Items[item]
	if i == nil {
		return "missing"
	}
	if i.Status != "free" {
		return "conflict"
	}
	if !positive(units) {
		return "invalid"
	}
	if units > i.Units-i.Released-i.Reserved {
		return "shortage"
	}
	i.Reserved += units
	r.Deliveries[id] = &Delivery{Item: item, Status: "staged", Units: units}
	return ""
}

func (r *Register) Retract(id string) string {
	d := r.Deliveries[id]
	if d == nil {
		return "missing"
	}
	if d.Status != "staged" {
		return "conflict"
	}
	r.Items[d.Item].Reserved -= d.Units
	d.Status = "cancelled"
	return ""
}

func (r *Register) Consign(id string) string {
	d := r.Deliveries[id]
	if d == nil {
		return "missing"
	}
	if d.Status != "staged" {
		return "conflict"
	}
	d.Status = "pending"
	return ""
}

func (r *Register) Unload(id string, dock ReceivingDock) string {
	d := r.Deliveries[id]
	if d == nil {
		return "missing"
	}
	if d.Status != "pending" {
		return "conflict"
	}
	i := r.Items[d.Item]
	site := r.Declarations[i.Declaration].Site
	// A pending delivery cannot change. Only this issuer can have made the receipt.
	if failure := dock.Receive(id, site, i.SKU, d.Units); failure != "" && failure != "duplicate" {
		return failure
	}
	i.Reserved -= d.Units
	i.Released += d.Units
	if i.Released == i.Units {
		i.Status = "stocked"
	}
	d.Status = "delivered"
	return ""
}

func (r *Register) Finish(id string) string {
	d := r.Declarations[id]
	if failure := d.require("cleared"); failure != "" {
		return failure
	}
	for _, i := range r.Items {
		if i.Declaration == id && i.Status != "removed" && i.Status != "stocked" {
			return "incomplete"
		}
	}
	d.Status = "closed"
	return ""
}

type Totals struct {
	Duty, VAT, Penalty, Paid, Outstanding, Released int
}

func (r *Register) Summary(importer string) (map[string]*Totals, string) {
	if r.Importers[importer] == nil {
		return nil, "missing"
	}
	bySite := make(map[string]*Totals)
	for _, d := range r.Declarations {
		if d.Importer != importer || d.Status == "withdrawn" {
			continue
		}
		if bySite[d.Site] == nil {
			bySite[d.Site] = &Totals{}
		}
		t := bySite[d.Site]
		t.Duty += d.Duty
		t.VAT += d.VAT
		t.Penalty += d.Penalty
		t.Paid += d.Paid
		t.Outstanding += d.Outstanding()
	}
	for _, i := range r.Items {
		d := r.Declarations[i.Declaration]
		if d.Importer == importer && d.Status != "withdrawn" {
			bySite[d.Site].Released += i.Released
		}
	}
	return bySite, ""
}
