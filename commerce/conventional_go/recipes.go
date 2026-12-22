package main

import (
	"fmt"
	"network/wire"
)

type recipe struct {
	SKU, Author, Approver, Status string
	Minutes                       int
	Ingredients                   []string
}

type ingredient struct {
	SKU                     string
	Units, Price, Shrinkage int
}

func (p *plantState) addIngredient(c wire.Command) wire.Result {
	if _, ok := p.Ingredients[c.ID]; ok {
		return result("duplicate")
	}
	r := p.Recipes[c.Ref]
	if r == nil {
		return result("missing")
	}
	if r.Status != "draft" {
		return result("conflict")
	}
	if c.SKU == r.SKU {
		return result("mismatch")
	}
	for _, id := range r.Ingredients {
		if p.Ingredients[id].SKU == c.SKU {
			return result("mismatch")
		}
	}
	if c.Units < 1 || c.Units > 100 || c.Amount < 1 || c.Amount > 100_000 || c.Tax < 0 || c.Tax > 5000 {
		return result("invalid")
	}
	if len(r.Ingredients) >= 16 {
		return result("limit")
	}
	p.Ingredients[c.ID] = ingredient{SKU: c.SKU, Units: c.Units, Price: c.Amount, Shrinkage: c.Tax}
	r.Ingredients = append(r.Ingredients, c.ID)
	return result("ok")
}

// Round once per component for the whole run. Each plan takes a fresh copy.
func (p *plantState) requirements(r *recipe, target int) map[string]*materialNeed {
	needs := make(map[string]*materialNeed, len(r.Ingredients))
	for _, id := range r.Ingredients {
		i := p.Ingredients[id]
		required := (target*i.Units*(10_000+i.Shrinkage) + 9999) / 10_000
		needs[id] = &materialNeed{SKU: i.SKU, Required: required, Standard: required * i.Price}
	}
	return needs
}

func (p *plantState) revision(c wire.Command) wire.Result {
	r := p.Recipes[c.ID]
	if c.Op == "recipe" {
		if r != nil {
			return result("duplicate")
		}
		if c.Units < 1 || c.Units > 600 {
			return result("invalid")
		}
		p.Recipes[c.ID] = &recipe{SKU: c.SKU, Minutes: c.Units, Author: c.Actor, Status: "draft"}
		return result("ok")
	}
	if r == nil {
		return result("missing")
	}
	switch c.Op {
	case "revision":
		return row(c.ID, r.SKU, r.Minutes, r.Author, r.Approver, r.Status)
	case "standard":
		if r.Status == "draft" {
			return result("conflict")
		}
		if c.Units < 1 || c.Units > 1000 {
			return result("invalid")
		}
		rows := make(map[string]string)
		for id, n := range p.requirements(r, c.Units) {
			rows[id] = fmt.Sprintf("%s:%d:%d", n.SKU, n.Required, n.Standard)
		}
		return wire.Result{Code: "ok", Rows: rows}
	case "approve":
		if r.Status != "draft" {
			return result("conflict")
		}
		if c.Actor == r.Author {
			return result("forbidden")
		}
		if len(r.Ingredients) == 0 {
			return result("empty")
		}
		for _, old := range p.Recipes {
			if old.SKU == r.SKU && old.Status == "active" {
				old.Status = "superseded"
			}
		}
		r.Status, r.Approver = "active", c.Actor
	}
	return result("ok")
}
