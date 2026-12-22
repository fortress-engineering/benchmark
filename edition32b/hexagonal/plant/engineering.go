package plant

import "network/application"

type Recipe struct {
	SKU, Author, Approver, Status string
	Minutes                       int
	Lines                         []string
}

type Ingredient struct {
	SKU                     string
	Units, Price, Shrinkage int
}

func (f *Factory) Draft(id, sku, author string, minutes int) application.Status {
	if f.Recipes[id] != nil {
		return application.Duplicate
	}
	if minutes < 1 || minutes > 600 {
		return application.Invalid
	}
	f.Recipes[id] = &Recipe{SKU: sku, Author: author, Minutes: minutes, Status: "draft"}
	return application.OK
}

func (f *Factory) AddIngredient(id, recipe string, line Ingredient) application.Status {
	if _, found := f.Ingredients[id]; found {
		return application.Duplicate
	}
	r := f.Recipes[recipe]
	if r == nil {
		return application.Missing
	}
	if r.Status != "draft" {
		return application.Conflict
	}
	if r.SKU == line.SKU {
		return "mismatch"
	}
	for _, key := range r.Lines {
		if f.Ingredients[key].SKU == line.SKU {
			return "mismatch"
		}
	}
	if line.Units < 1 || line.Units > 100 || line.Price < 1 || line.Price > 100000 || line.Shrinkage < 0 || line.Shrinkage > 5000 {
		return application.Invalid
	}
	if len(r.Lines) >= 16 {
		return "limit"
	}
	f.Ingredients[id] = line
	r.Lines = append(r.Lines, id)
	return application.OK
}

func (f *Factory) Approve(id, actor string) application.Status {
	r := f.Recipes[id]
	if r == nil {
		return application.Missing
	}
	if r.Status != "draft" {
		return application.Conflict
	}
	if actor == r.Author {
		return application.Forbidden
	}
	if len(r.Lines) == 0 {
		return "empty"
	}
	for _, prior := range f.Recipes {
		if prior.SKU == r.SKU && prior.Status == "active" {
			prior.Status = "superseded"
		}
	}
	r.Status, r.Approver = "active", actor
	return application.OK
}

type Requirement struct {
	SKU            string
	Required, Cost int
	Drawn, Used    int
}

func (f *Factory) Standard(id string, units int) (map[string]*Requirement, application.Status) {
	r := f.Recipes[id]
	if r == nil {
		return nil, application.Missing
	}
	if r.Status == "draft" {
		return nil, application.Conflict
	}
	if units < 1 || units > 1000 {
		return nil, application.Invalid
	}
	lines := make(map[string]*Requirement, len(r.Lines))
	for _, key := range r.Lines {
		line := f.Ingredients[key]
		// Round once for the entire batch, including the shrinkage allowance.
		required := (units*line.Units*(10000+line.Shrinkage) + 9999) / 10000
		lines[key] = &Requirement{SKU: line.SKU, Required: required, Cost: required * line.Price}
	}
	return lines, application.OK
}
