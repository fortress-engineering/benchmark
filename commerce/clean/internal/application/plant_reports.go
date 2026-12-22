package application

import "network/internal/domain"

func (p *Plant) postJob(c Command) domain.Fault {
	if p.Entries[c.ID] != nil {
		return duplicate
	}
	j := p.Jobs[c.Ref]
	if j == nil {
		return missing
	}
	e, f := j.Post(c.ID, c.Ref, c.Actor, p.Rosters[j.Shift].Team, p.Today)
	if f != "" {
		return f
	}
	p.Entries[c.ID] = e
	return ""
}

func (p *Plant) seal(id, site string) domain.Fault {
	if p.Statements[id] != nil {
		return duplicate
	}
	s := &domain.FactoryStatement{Site: site, Day: p.Today}
	for _, j := range p.Jobs {
		if p.Rosters[j.Shift].Site == site {
			s.Include(*j, p.Entries[j.Entry])
		}
	}
	p.Statements[id] = s
	return ""
}

type Standards map[string]*domain.Requirement
type Needs map[string]*domain.Requirement

func (p *Plant) plantQuery(c Command) Result {
	id := c.ID
	switch c.Op {
	case "revision":
		return read(id, p.Recipes[id])
	case "standard":
		r := p.Recipes[id]
		if r == nil {
			return outcome(missing)
		}
		lines, f := r.Standard(c.Units)
		if f != "" {
			return outcome(f)
		}
		return Result{View: Standards(lines)}
	case "load":
		return read(id, p.Rosters[id])
	case "input":
		return read(id, p.Slips[id])
	case "entry":
		return read(id, p.Entries[id])
	case "report":
		return read(id, p.Statements[id])
	case "trace":
		return Result{View: p.trace(id)}
	case "sheet", "need", "quality", "disruption", "variance", "sources":
		j := p.Jobs[id]
		if j == nil {
			return outcome(missing)
		}
		switch c.Op {
		case "sheet":
			return read(id, j)
		case "need":
			return Result{View: Needs(j.Requirements)}
		case "quality":
			return read(id, &j.Inspection)
		case "disruption":
			return Result{Key: id, View: j.Stops.Through(p.Today)}
		case "variance":
			v, f := j.Variance()
			if f != "" {
				return outcome(f)
			}
			return read(id, &v)
		case "sources":
			return Result{View: p.sources(id)}
		}
	}
	return outcome(unknown)
}
