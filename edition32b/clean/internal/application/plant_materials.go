package application

import "network/internal/domain"

func (p *Plant) issue(c PlantCommand) domain.Fault {
	if p.Slips[c.ID] != nil {
		return duplicate
	}
	j := p.Jobs[c.Ref]
	if j == nil {
		return missing
	}
	s := &domain.Slip{Job: c.Ref, Ingredient: c.Key, Lot: c.Actor, Units: c.Units, Price: c.Amount}
	if f := j.Issue(s); f != "" {
		return f
	}
	p.Slips[c.ID] = s
	return ""
}

// The plant exclusively owns these warehouse IDs. Once issued, a slip
// cannot be withdrawn and a dispatched reservation cannot be cancelled.
func (p *Plant) draw(c Command, stock PlantStock) domain.Fault {
	s := p.Slips[c.ID]
	if s == nil {
		return missing
	}
	if s.Status == "consumed" {
		return ""
	}
	j := p.Jobs[s.Job]
	roster := p.Rosters[j.Shift]
	if c.Op == "secure" {
		if s.Status == "held" {
			return ""
		}
		sku := j.Requirements[s.Ingredient].SKU
		if f := stock.Reserve(c.ID, roster.Site, sku, s.Units); f != "" && f != duplicate {
			return f
		}
		s.Status = "held"
		return ""
	}
	if s.Status != "held" {
		return domain.Conflict
	}
	if p.Today < roster.Day {
		return "early"
	}
	if f := stock.Dispatch(c.ID); f != "" && f != domain.Conflict {
		return f
	}
	j.Consume(s)
	return ""
}

func (p *Plant) store(id string, stock PlantStock) domain.Fault {
	j := p.Jobs[id]
	if j == nil {
		return missing
	}
	if j.Status == "stocked" {
		return ""
	}
	if j.Status != "released" {
		return domain.Conflict
	}
	site, sku := p.Rosters[j.Shift].Site, p.Recipes[j.Recipe].SKU
	if f := stock.Receive(id, site, sku, j.Inspection.Good); f != "" && f != duplicate {
		return f
	}
	j.Status = "stocked"
	j.Inspection.Stocked = j.Inspection.Good
	return ""
}

type LotUse struct {
	SKU, Status          string
	Units, Good, Stocked int
}
type MaterialSource struct {
	Lot, SKU string
	Units    int
}

func (p *Plant) trace(lot string) map[string]LotUse {
	uses := make(map[string]LotUse)
	for _, s := range p.Slips {
		if s.Lot != lot || s.Status != "consumed" {
			continue
		}
		j := p.Jobs[s.Job]
		uses[s.Job] = LotUse{SKU: p.Recipes[j.Recipe].SKU, Status: j.Status, Units: uses[s.Job].Units + s.Units, Good: j.Inspection.Good, Stocked: j.Inspection.Stocked}
	}
	return uses
}

func (p *Plant) sources(id string) map[string]MaterialSource {
	sources := make(map[string]MaterialSource)
	for key, s := range p.Slips {
		if s.Job == id && s.Status == "consumed" {
			line := p.Jobs[id].Requirements[s.Ingredient]
			sources[key] = MaterialSource{Lot: s.Lot, SKU: line.SKU, Units: s.Units}
		}
	}
	return sources
}
