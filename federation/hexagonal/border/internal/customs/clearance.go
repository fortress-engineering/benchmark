package customs

type Payment struct {
	Declaration, Wire, Actor string
	Amount                   int
}

type Treasury interface {
	Transfer(id string) (principal int, maker, status, failure string)
}

type InspectorMandates interface {
	SignInspection(id, mandate, unit, actor string, items int) string
}

func (r *Register) Inspect(id, actor, kind string, penalty int) string {
	d := r.Declarations[id]
	if failure := d.require("filed"); failure != "" {
		return failure
	}
	if actor == r.Importers[d.Importer].Broker {
		return "separation"
	}
	switch {
	case kind == "clear" && penalty == 0:
		d.Status = "examined"
	case kind == "hold" && positive(penalty):
		d.Status = "held"
	default:
		return "invalid"
	}
	d.Inspector, d.Penalty = actor, penalty
	return ""
}

func (r *Register) Appeal(id, actor string) string {
	d := r.Declarations[id]
	if failure := d.require("held"); failure != "" {
		return failure
	}
	if actor != r.Importers[d.Importer].Broker {
		return "denied"
	}
	d.Status = "appealed"
	return ""
}

func (r *Register) Decide(id, actor string, penalty int) string {
	d := r.Declarations[id]
	if failure := d.require("appealed"); failure != "" {
		return failure
	}
	if actor == d.Inspector || actor == r.Importers[d.Importer].Broker {
		return "separation"
	}
	if penalty < 0 || penalty > d.Penalty {
		return "invalid"
	}
	d.Penalty, d.Status = penalty, "examined"
	return ""
}

func (r *Register) Concede(id string) string {
	d := r.Declarations[id]
	if failure := d.require("held"); failure != "" {
		return failure
	}
	d.Status = "examined"
	return ""
}

func (r *Register) Remit(id, declaration, wireID string, amount int, actor string, treasury Treasury) string {
	if _, exists := r.Payments[id]; exists {
		return "duplicate"
	}
	d := r.Declarations[declaration]
	if failure := d.require("examined"); failure != "" {
		return failure
	}
	if !positive(amount) || amount > d.Outstanding() {
		return "invalid"
	}
	for _, p := range r.Payments {
		if p.Wire == wireID {
			return "duplicate"
		}
	}
	principal, maker, status, failure := treasury.Transfer(wireID)
	if failure != "" {
		return failure
	}
	if status != "final" {
		return "waiting"
	}
	if principal != amount || maker != actor {
		return "mismatch"
	}
	r.Payments[id] = Payment{Declaration: declaration, Wire: wireID, Amount: amount, Actor: actor}
	d.Paid += amount
	return ""
}

func (r *Register) Authorize(id, mandate, actor string, mandates InspectorMandates) string {
	d := r.Declarations[id]
	if failure := d.require("examined"); failure != "" {
		return failure
	}
	if d.Outstanding() != 0 {
		return "balance"
	}
	importer := r.Importers[d.Importer]
	if actor == d.Inspector || actor == importer.Broker {
		return "separation"
	}
	var bonded []*Item
	for _, i := range r.Items {
		if i.Declaration == id && i.Status == "bonded" {
			bonded = append(bonded, i)
		}
	}
	if failure := mandates.SignInspection(id, mandate, importer.Unit, actor, len(bonded)); failure != "" {
		return failure
	}
	r.Bonds[d.Bond].Exposure -= d.Duty + d.VAT
	d.Status = "cleared"
	for _, i := range bonded {
		i.Status = "free"
	}
	return ""
}
