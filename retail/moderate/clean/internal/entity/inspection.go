package entity

import "orders/internal/forms"

func (n *Network) Inspect(id, actor, role string, s Sale, damaged int) string {
	if s.Phase != "returned" {
		return "conflict"
	}
	if actor == "" || role != "quality" {
		return "forbidden"
	}
	if _, found := n.data.Inspections[id]; found {
		return "duplicate"
	}
	if damaged < 0 || damaged > s.Quantity {
		return "invalid"
	}
	if n.data.Inspections == nil {
		n.data.Inspections = map[string]forms.Inspection{}
	}
	n.data.Inspections[id] = forms.Inspection{Inspector: actor, Damaged: damaged}
	return "ok"
}
func (n Network) Recover(id, actor, role string, quantity int) string {
	record, ok := n.data.Inspections[id]
	if !ok {
		return "unknown_inspection"
	}
	if actor == "" || role != "supplier" || actor == record.Inspector {
		return "forbidden"
	}
	if quantity <= 0 || quantity > record.Damaged-record.Recovered {
		return "capacity"
	}
	record.Recovered += quantity
	n.data.Inspections[id] = record
	return "ok"
}
