package domain

type Recipe struct {
	SKU, Author, Approver, Status string
	Minutes                       int
	Components                    map[string]Ingredient
}

type Ingredient struct {
	SKU                     string
	Units, Price, Shrinkage int
}

type Requirement struct {
	SKU                         string
	Required, Cost, Drawn, Used int
}

func (r *Recipe) Add(id string, line Ingredient) Fault {
	if r.Status != "draft" {
		return Conflict
	}
	if line.SKU == r.SKU {
		return "mismatch"
	}
	for _, prior := range r.Components {
		if prior.SKU == line.SKU {
			return "mismatch"
		}
	}
	if line.Units < 1 || line.Units > 100 || line.Price < 1 || line.Price > 100000 || line.Shrinkage < 0 || line.Shrinkage > 5000 {
		return Invalid
	}
	if len(r.Components) >= 16 {
		return "limit"
	}
	r.Components[id] = line
	return ""
}

func (r *Recipe) Activate(actor string, prior *Recipe) Fault {
	if r.Status != "draft" {
		return Conflict
	}
	if r.Author == actor {
		return Forbidden
	}
	if len(r.Components) == 0 {
		return "empty"
	}
	if prior != nil {
		prior.Status = "superseded"
	}
	r.Status, r.Approver = "active", actor
	return ""
}

// Each batch rounds up once per component, including the shrinkage allowance.
func (r Recipe) Standard(target int) (map[string]*Requirement, Fault) {
	if r.Status == "draft" {
		return nil, Conflict
	}
	if target < 1 || target > 1000 {
		return nil, Invalid
	}
	lines := make(map[string]*Requirement, len(r.Components))
	for id, input := range r.Components {
		units := (target*input.Units*(10000+input.Shrinkage) + 9999) / 10000
		lines[id] = &Requirement{SKU: input.SKU, Required: units, Cost: units * input.Price}
	}
	return lines, ""
}
