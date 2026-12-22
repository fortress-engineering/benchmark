package customs

import "sort"

type Bond struct {
	Importer                string
	Limit, Expiry, Exposure int
}

type Declaration struct {
	Importer, Site, Origin, Status, Bond, Inspector string
	Duty, VAT, Paid, Penalty                        int
}

func (d *Declaration) Outstanding() int { return d.Duty + d.VAT + d.Penalty - d.Paid }

type Item struct {
	Declaration, SKU, Status         string
	Units, Value, Released, Reserved int
	Assessment
}

func (r *Register) Guarantee(id, importer string, limit, expiry int) string {
	if r.Bonds[id] != nil {
		return "duplicate"
	}
	if failure := r.licensed(importer); failure != "" {
		return failure
	}
	if !positive(limit) || expiry < r.Today || expiry > 365000 {
		return "invalid"
	}
	r.Bonds[id] = &Bond{Importer: importer, Limit: limit, Expiry: expiry}
	return ""
}

func (r *Register) Manifest(id, importer, site, origin, actor string) string {
	if r.Declarations[id] != nil {
		return "duplicate"
	}
	if failure := r.licensed(importer); failure != "" {
		return failure
	}
	if actor != r.Importers[importer].Broker {
		return "denied"
	}
	r.Declarations[id] = &Declaration{Importer: importer, Site: site, Origin: origin, Status: "draft"}
	return ""
}

func (d *Declaration) require(status string) string {
	if d == nil {
		return "missing"
	}
	if d.Status != status {
		return "conflict"
	}
	return ""
}

func (r *Register) List(id, declaration, sku string, units, value int) string {
	if r.Items[id] != nil {
		return "duplicate"
	}
	if failure := r.Declarations[declaration].require("draft"); failure != "" {
		return failure
	}
	if units < 1 || units > 10000 || !positive(value) {
		return "invalid"
	}
	r.Items[id] = &Item{Declaration: declaration, SKU: sku, Units: units, Value: value, Status: "listed"}
	return ""
}

func (r *Register) Remove(id string) string {
	i := r.Items[id]
	if i == nil {
		return "missing"
	}
	if i.Status != "listed" || r.Declarations[i.Declaration].Status != "draft" {
		return "conflict"
	}
	i.Status = "removed"
	return ""
}

func (r *Register) File(id, bond string) string {
	d := r.Declarations[id]
	if failure := d.require("draft"); failure != "" {
		return failure
	}
	if failure := r.licensed(d.Importer); failure != "" {
		return failure
	}
	b := r.Bonds[bond]
	if b == nil {
		return "missing"
	}
	if b.Importer != d.Importer {
		return "mismatch"
	}
	if b.Expiry < r.Today {
		return "expired"
	}
	var listed []string
	for key, item := range r.Items {
		if item.Declaration == id && item.Status == "listed" {
			listed = append(listed, key)
		}
	}
	if len(listed) == 0 {
		return "empty"
	}
	sort.Strings(listed)

	// Bind all classifications together only after every quote and the total fit.
	assessments := make([]Assessment, len(listed))
	var duty, vat int
	for n, key := range listed {
		i := r.Items[key]
		a, failure := r.Quote(i.SKU, d.Origin, i.Value)
		if failure != "" {
			return failure
		}
		assessments[n] = a
		duty += a.Duty
		vat += a.VAT
	}
	if duty+vat > b.Limit-b.Exposure {
		return "limit"
	}
	b.Exposure += duty + vat
	d.Bond, d.Duty, d.VAT, d.Status = bond, duty, vat, "filed"
	for n, key := range listed {
		i := r.Items[key]
		i.Assessment, i.Status = assessments[n], "bonded"
	}
	return ""
}

func (r *Register) Withdraw(id string) string {
	d := r.Declarations[id]
	if d == nil {
		return "missing"
	}
	if d.Status != "draft" && d.Status != "filed" {
		return "conflict"
	}
	if d.Status == "filed" {
		r.Bonds[d.Bond].Exposure -= d.Duty + d.VAT
	}
	d.Status = "withdrawn"
	for _, i := range r.Items {
		if i.Declaration == id && i.Status != "removed" {
			i.Status = "cancelled"
		}
	}
	return ""
}
