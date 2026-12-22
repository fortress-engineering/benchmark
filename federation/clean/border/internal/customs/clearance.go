package customs

import "network/group/border/internal/customs/model"

func (o Office) Inspect(id, actor, kind string, amount int) string {
	d := o.Declarations[id]
	if err := d.Require("filed"); err != "" {
		return err
	}
	return d.Inspect(actor, o.Importers[d.Importer].Broker, kind, amount)
}
func (o Office) Appeal(id, actor string) string {
	d := o.Declarations[id]
	if err := d.Require("held"); err != "" {
		return err
	}
	if actor != o.Importers[d.Importer].Broker {
		return "denied"
	}
	d.Status = "appealed"
	return ""
}
func (o Office) Decide(id, actor string, amount int) string {
	d := o.Declarations[id]
	if err := d.Require("appealed"); err != "" {
		return err
	}
	return d.Decide(actor, o.Importers[d.Importer].Broker, amount)
}
func (o Office) Concede(id string) string {
	d := o.Declarations[id]
	if err := d.Require("held"); err != "" {
		return err
	}
	d.Status = "examined"
	return ""
}

func (o Office) Remit(id string, p model.Payment) string {
	if o.Payments[id] != nil {
		return "duplicate"
	}
	d := o.Declarations[p.Declaration]
	if err := d.Require("examined"); err != "" {
		return err
	}
	if p.Amount <= 0 || p.Amount > 1000000 || p.Amount > d.Outstanding() {
		return "invalid"
	}
	for _, prior := range o.Payments {
		if prior.Wire == p.Wire {
			return "duplicate"
		}
	}
	w, err := o.Partners.Wire(p.Wire)
	if err != "" {
		return err
	}
	if w.Status != "final" {
		return "waiting"
	}
	if w.Principal != p.Amount || w.Maker != p.Actor {
		return "mismatch"
	}
	d.Paid += p.Amount
	o.Payments[id] = &p
	return ""
}

func (o Office) Authorize(id, key, actor string) string {
	d := o.Declarations[id]
	if err := d.Require("examined"); err != "" {
		return err
	}
	if d.Outstanding() != 0 {
		return "balance"
	}
	importer := o.Importers[d.Importer]
	if !d.Independent(actor, importer.Broker) {
		return "separation"
	}
	var bonded []*model.Item
	for _, i := range o.Items {
		if i.Declaration == id && i.Status == "bonded" {
			bonded = append(bonded, i)
		}
	}
	if err := o.Partners.SignClearance(id, key, importer.Unit, actor, len(bonded)); err != "" {
		return err
	}
	o.Bonds[d.Bond].Exposure -= d.Tax()
	d.Status = "cleared"
	for _, i := range bonded {
		i.Status = "free"
	}
	return ""
}

func (o Office) Permit(id, ref string, units int) string {
	if o.Deliveries[id] != nil {
		return "duplicate"
	}
	if err := o.Items[ref].Reserve(units); err != "" {
		return err
	}
	o.Deliveries[id] = &model.Delivery{Item: ref, Units: units, Status: "staged"}
	return ""
}
func (o Office) Retract(id string) string {
	p := o.Deliveries[id]
	if err := p.Require("staged"); err != "" {
		return err
	}
	o.Items[p.Item].Reserved -= p.Units
	p.Status = "cancelled"
	return ""
}
func (o Office) Consign(id string) string {
	p := o.Deliveries[id]
	if err := p.Require("staged"); err != "" {
		return err
	}
	p.Status = "pending"
	return ""
}
func (o Office) Unload(id string) string {
	p := o.Deliveries[id]
	if err := p.Require("pending"); err != "" {
		return err
	}
	i := o.Items[p.Item]
	site := o.Declarations[i.Declaration].Site
	if err := o.Partners.Receive(id, site, i.SKU, p.Units); err != "" && err != "duplicate" {
		return err
	}
	i.Stock(p.Units)
	p.Status = "delivered"
	return ""
}
func (o Office) Finish(id string) string {
	d := o.Declarations[id]
	if err := d.Require("cleared"); err != "" {
		return err
	}
	for _, i := range o.Items {
		if i.Declaration == id && i.Status != "removed" && i.Status != "stocked" {
			return "incomplete"
		}
	}
	d.Status = "closed"
	return ""
}

type Totals struct{ Duty, VAT, Penalty, Paid, Outstanding, Released int }

func (o Office) Summary(id string) (map[string]*Totals, string) {
	if o.Importers[id] == nil {
		return nil, "missing"
	}
	out := make(map[string]*Totals)
	for _, d := range o.Declarations {
		if d.Importer != id || d.Status == "withdrawn" {
			continue
		}
		if out[d.Site] == nil {
			out[d.Site] = new(Totals)
		}
		t := out[d.Site]
		t.Duty += d.Duty
		t.VAT += d.VAT
		t.Penalty += d.Penalty
		t.Paid += d.Paid
		t.Outstanding += d.Outstanding()
	}
	for _, i := range o.Items {
		d := o.Declarations[i.Declaration]
		if d.Importer == id && d.Status != "withdrawn" {
			out[d.Site].Released += i.Released
		}
	}
	return out, ""
}
