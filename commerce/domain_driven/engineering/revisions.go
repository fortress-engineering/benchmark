// Package engineering owns recipe revisions and their approved standards.
package engineering

import "network/decision"

type Catalog struct {
	Recipes          map[string]*Revision
	IngredientRecipe map[string]string
	Active           map[string]string
}

func New() Catalog {
	return Catalog{Recipes: map[string]*Revision{}, IngredientRecipe: map[string]string{}, Active: map[string]string{}}
}

type Revision struct {
	SKU, Author, Approver, Status string
	Minutes                       int
	Components                    map[string]Component
}

type Component struct {
	SKU                     string
	Units, Price, Shrinkage int
}

func (c Catalog) Draft(id, sku, author string, minutes int) decision.Code {
	if c.Recipes[id] != nil {
		return decision.Duplicate
	}
	if minutes < 1 || minutes > 600 {
		return decision.Invalid
	}
	c.Recipes[id] = &Revision{SKU: sku, Author: author, Minutes: minutes, Status: "draft", Components: map[string]Component{}}
	return decision.OK
}

func (r *Revision) require(status string) decision.Code {
	if r == nil {
		return decision.Missing
	}
	if r.Status != status {
		return decision.Conflict
	}
	return decision.OK
}

func (c Catalog) Add(id, ref string, part Component) decision.Code {
	if _, exists := c.IngredientRecipe[id]; exists {
		return decision.Duplicate
	}
	r := c.Recipes[ref]
	if d := r.require("draft"); d != decision.OK {
		return d
	}
	if part.SKU == r.SKU {
		return "mismatch"
	}
	for _, existing := range r.Components {
		if part.SKU == existing.SKU {
			return "mismatch"
		}
	}
	if part.Units < 1 || part.Units > 100 || part.Price < 1 || part.Price > 100000 || part.Shrinkage < 0 || part.Shrinkage > 5000 {
		return decision.Invalid
	}
	if len(r.Components) >= 16 {
		return "limit"
	}
	r.Components[id] = part
	c.IngredientRecipe[id] = ref
	return decision.OK
}

func (c Catalog) Approve(id, actor string) decision.Code {
	r := c.Recipes[id]
	if d := r.require("draft"); d != decision.OK {
		return d
	}
	if actor == r.Author {
		return decision.Forbidden
	}
	if len(r.Components) == 0 {
		return "empty"
	}
	if previous, ok := c.Active[r.SKU]; ok {
		c.Recipes[previous].Status = "superseded"
	}
	r.Status, r.Approver = "active", actor
	c.Active[r.SKU] = id
	return decision.OK
}

func (r *Revision) Active() decision.Code {
	return r.require("active")
}

type Requirement struct {
	SKU            string
	Required, Cost int
}

// Standard returns a fresh bill of materials. Round once per component
// across the entire batch, including the allowance.
func (r *Revision) Standard(target int) (map[string]Requirement, decision.Code) {
	if r == nil {
		return nil, decision.Missing
	}
	if r.Status == "draft" {
		return nil, decision.Conflict
	}
	if target < 1 || target > 1000 {
		return nil, decision.Invalid
	}
	lines := map[string]Requirement{}
	for id, part := range r.Components {
		required := (target*part.Units*(10000+part.Shrinkage) + 9999) / 10000
		lines[id] = Requirement{SKU: part.SKU, Required: required, Cost: required * part.Price}
	}
	return lines, decision.OK
}
