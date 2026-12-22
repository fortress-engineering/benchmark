package customs

import (
	"network/group/border/internal/customs/model"
	"sort"
)

func (o Office) Manifest(id, ref, site, origin, actor string) string {
	if o.Declarations[id] != nil {
		return "duplicate"
	}
	i := o.Importers[ref]
	if err := i.Licensed(); err != "" {
		return err
	}
	if actor != i.Broker {
		return "denied"
	}
	o.Declarations[id] = &model.Declaration{Importer: ref, Site: site, Origin: origin, Status: "draft"}
	return ""
}

func (o Office) Goods(id, ref, sku string, units, price int) string {
	if o.Items[id] != nil {
		return "duplicate"
	}
	if err := o.Declarations[ref].Require("draft"); err != "" {
		return err
	}
	if units <= 0 || units > 10000 || price <= 0 || price > 1000000 {
		return "invalid"
	}
	o.Items[id] = &model.Item{Declaration: ref, SKU: sku, Units: units, Value: price, Status: "listed"}
	return ""
}

func (o Office) Remove(id string) string {
	i := o.Items[id]
	if i == nil {
		return "missing"
	}
	if i.Status != "listed" || o.Declarations[i.Declaration].Status != "draft" {
		return "conflict"
	}
	i.Status = "removed"
	return ""
}

func (o Office) File(id, key string) string {
	d := o.Declarations[id]
	if err := d.Require("draft"); err != "" {
		return err
	}
	if err := o.Importers[d.Importer].Licensed(); err != "" {
		return err
	}
	b := o.Bonds[key]
	if err := b.Eligible(d.Importer, o.Today); err != "" {
		return err
	}
	var listed []string
	for item, i := range o.Items {
		if i.Declaration == id && i.Status == "listed" {
			listed = append(listed, item)
		}
	}
	if len(listed) == 0 {
		return "empty"
	}
	sort.Strings(listed)
	// Compute every assessment before reserving the surety or changing an item.
	assessments := make([]model.Assessment, len(listed))
	var duty, vat int
	for n, item := range listed {
		i := o.Items[item]
		a, err := o.Quote(i.SKU, d.Origin, i.Value)
		if err != "" {
			return err
		}
		assessments[n] = a
		duty += a.Duty
		vat += a.VAT
	}
	if err := b.Reserve(duty + vat); err != "" {
		return err
	}
	d.Duty, d.VAT, d.Bond, d.Status = duty, vat, key, "filed"
	for n, item := range listed {
		i := o.Items[item]
		i.Assessment, i.Status = assessments[n], "bonded"
	}
	return ""
}

func (o Office) Withdraw(id string) string {
	d := o.Declarations[id]
	if d == nil {
		return "missing"
	}
	switch d.Status {
	case "filed":
		o.Bonds[d.Bond].Exposure -= d.Tax()
	case "draft":
	default:
		return "conflict"
	}
	d.Status = "withdrawn"
	for _, i := range o.Items {
		if i.Declaration == id && i.Status != "removed" {
			i.Status = "cancelled"
		}
	}
	return ""
}
