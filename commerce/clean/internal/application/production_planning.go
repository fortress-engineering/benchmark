package application

import "network/internal/domain"

func (p *Plant) engineer(c Command) domain.Fault {
	switch c.Op {
	case "recipe":
		if p.Recipes[c.ID] != nil {
			return duplicate
		}
		if c.Units < 1 || c.Units > 600 {
			return domain.Invalid
		}
		p.Recipes[c.ID] = &domain.Recipe{SKU: c.SKU, Author: c.Actor, Minutes: c.Units, Status: "draft", Components: make(map[string]domain.Ingredient)}
	case "ingredient":
		if _, exists := p.Ingredients[c.ID]; exists {
			return duplicate
		}
		r := p.Recipes[c.Ref]
		if r == nil {
			return missing
		}
		line := domain.Ingredient{SKU: c.SKU, Units: c.Units, Price: c.Amount, Shrinkage: c.Tax}
		if f := r.Add(c.ID, line); f != "" {
			return f
		}
		p.Ingredients[c.ID] = c.Ref
	case "approve":
		r := p.Recipes[c.ID]
		if r == nil {
			return missing
		}
		if f := r.Activate(c.Actor, p.Recipes[p.Active[r.SKU]]); f != "" {
			return f
		}
		p.Active[r.SKU] = c.ID
	}
	return ""
}

func (p *Plant) roster(c Command) domain.Fault {
	if p.Rosters[c.ID] != nil {
		return duplicate
	}
	if c.Day < p.Today || c.Day > domain.LastProductionDay || c.Units <= 0 || c.Amount <= 0 {
		return domain.Invalid
	}
	for _, r := range p.Rosters {
		if r.Team == c.Actor && r.Day == c.Day {
			return duplicate
		}
	}
	p.Rosters[c.ID] = &domain.Roster{Site: c.Site, Team: c.Actor, Day: c.Day, Minutes: c.Units, Free: c.Units, Rate: c.Amount}
	return ""
}

func (p *Plant) planJob(c PlantCommand) domain.Fault {
	if p.Jobs[c.ID] != nil {
		return duplicate
	}
	recipe := p.Recipes[c.Ref]
	if recipe == nil {
		return missing
	}
	if recipe.Status != "active" {
		return domain.Conflict
	}
	roster := p.Rosters[c.Key]
	if roster == nil {
		return missing
	}
	j := &domain.Job{Recipe: c.Ref, Shift: c.Key, Target: c.Units, Due: c.Day, Planner: c.Actor}
	if f := roster.Schedule(p.Today, *recipe, j); f != "" {
		return f
	}
	p.Jobs[c.ID] = j
	return ""
}
