package customs

type item struct {
	ID, SKU, Status    string
	Units, Value       int
	Assessment         assessment
	Released, Reserved int
	Deliveries         map[string]*delivery
}

type delivery struct {
	Units  int
	Status string
}

func (i *item) permit(id string, units int) string {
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
	i.Deliveries[id] = &delivery{Units: units, Status: "staged"}
	return ""
}

func (i *item) retract(r *delivery) string {
	if r == nil {
		return "missing"
	}
	if r.Status != "staged" {
		return "conflict"
	}
	i.Reserved -= r.Units
	r.Status = "cancelled"
	return ""
}

func (r *delivery) consign() string {
	if r == nil {
		return "missing"
	}
	if r.Status != "staged" {
		return "conflict"
	}
	r.Status = "pending"
	return ""
}

func (i *item) unload(r *delivery, id, site string, depot receivingDock) string {
	if r.Status != "pending" {
		return "conflict"
	}
	if err := depot.receive(id, site, i.SKU, r.Units); err != "" {
		return err
	}
	i.Reserved -= r.Units
	i.Released += r.Units
	r.Status = "delivered"
	if i.Released == i.Units {
		i.Status = "stocked"
	}
	return ""
}
