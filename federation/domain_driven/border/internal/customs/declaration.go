package customs

import "sort"

type declaration struct {
	ID, Importer, Site, Origin, Status, Bond, Inspector string
	Duty, VAT, Paid, Penalty                            int
	Items                                               map[string]*item
}

func (d *declaration) require(status string) string {
	if d == nil {
		return "missing"
	}
	if d.Status != status {
		return "conflict"
	}
	return ""
}

func (d *declaration) list(id, sku string, units, value int) string {
	if err := d.require("draft"); err != "" {
		return err
	}
	if units < 1 || units > 10000 || !positive(value) {
		return "invalid"
	}
	d.Items[id] = &item{ID: id, SKU: sku, Units: units, Value: value, Status: "listed", Deliveries: map[string]*delivery{}}
	return ""
}

func (d *declaration) remove(i *item) string {
	if i == nil {
		return "missing"
	}
	if d.Status != "draft" || i.Status != "listed" {
		return "conflict"
	}
	i.Status = "removed"
	return ""
}

// Quote the whole manifest before reserving surety. Failed filings leave
// neither partial assessments nor exposure against the bond.
func (d *declaration) file(key string, s *surety, book tariffBook, today int) string {
	var ids []string
	for id, i := range d.Items {
		if i.Status == "listed" {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return "empty"
	}
	sort.Strings(ids)
	frozen := make([]assessment, len(ids))
	var duty, vat int
	for index, id := range ids {
		i := d.Items[id]
		assessment, err := book.quote(i.SKU, d.Origin, i.Value, today)
		if err != "" {
			return err
		}
		frozen[index] = assessment
		duty += assessment.Duty
		vat += assessment.VAT
	}
	if err := s.reserve(duty + vat); err != "" {
		return err
	}
	for index, id := range ids {
		i := d.Items[id]
		i.Assessment, i.Status = frozen[index], "bonded"
	}
	d.Duty, d.VAT, d.Bond, d.Status = duty, vat, key, "filed"
	return ""
}

func (d *declaration) withdraw(bonds map[string]*surety) string {
	if d == nil {
		return "missing"
	}
	switch d.Status {
	case "draft":
	case "filed":
		bonds[d.Bond].release(d.Duty + d.VAT)
	default:
		return "conflict"
	}
	d.Status = "withdrawn"
	for _, i := range d.Items {
		if i.Status != "removed" {
			i.Status = "cancelled"
		}
	}
	return ""
}

func (d *declaration) inspect(broker, actor, decision string, penalty int) string {
	if err := d.require("filed"); err != "" {
		return err
	}
	if actor == broker {
		return "separation"
	}
	switch {
	case decision == "clear" && penalty == 0:
		d.Status = "examined"
	case decision == "hold" && positive(penalty):
		d.Status = "held"
	default:
		return "invalid"
	}
	d.Inspector, d.Penalty = actor, penalty
	return ""
}

func (d *declaration) appeal(broker, actor string) string {
	if err := d.require("held"); err != "" {
		return err
	}
	if actor != broker {
		return "denied"
	}
	d.Status = "appealed"
	return ""
}

func (d *declaration) independent(broker, actor string) bool {
	return actor != broker && actor != d.Inspector
}

func (d *declaration) decide(broker, actor string, penalty int) string {
	if err := d.require("appealed"); err != "" {
		return err
	}
	if !d.independent(broker, actor) {
		return "separation"
	}
	if penalty < 0 || penalty > d.Penalty {
		return "invalid"
	}
	d.Penalty, d.Status = penalty, "examined"
	return ""
}

func (d *declaration) concede() string {
	if err := d.require("held"); err != "" {
		return err
	}
	d.Status = "examined"
	return ""
}

func (d *declaration) balance() int { return d.Duty + d.VAT + d.Penalty - d.Paid }

func (d *declaration) authorize(a *importer, bond *surety, mandate, actor string, signer authorizer) string {
	if err := d.require("examined"); err != "" {
		return err
	}
	if d.balance() != 0 {
		return "balance"
	}
	if !d.independent(a.Broker, actor) {
		return "separation"
	}
	var bonded []*item
	for _, i := range d.Items {
		if i.Status == "bonded" {
			bonded = append(bonded, i)
		}
	}
	if err := signer.sign(d.ID, mandate, a.Unit, actor, len(bonded)); err != "" {
		return err
	}
	bond.release(d.Duty + d.VAT)
	d.Status = "cleared"
	for _, i := range bonded {
		i.Status = "free"
	}
	return ""
}

func (d *declaration) finish() string {
	if err := d.require("cleared"); err != "" {
		return err
	}
	for _, i := range d.Items {
		if i.Status != "removed" && i.Status != "stocked" {
			return "incomplete"
		}
	}
	d.Status = "closed"
	return ""
}
