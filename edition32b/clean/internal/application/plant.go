package application

import "network/internal/domain"

type PlantCommand struct {
	Command
	Key string
}

type PlantStock interface {
	Reserve(id, site, sku string, units int) domain.Fault
	Dispatch(id string) domain.Fault
	Receive(id, site, sku string, units int) domain.Fault
}

type Plant struct {
	Today       int
	Recipes     map[string]*domain.Recipe
	Active      map[string]string
	Ingredients map[string]string
	Rosters     map[string]*domain.Roster
	Jobs        map[string]*domain.Job
	Slips       map[string]*domain.Slip
	Samples     map[string]*domain.Sample
	Entries     map[string]*domain.JobEntry
	Statements  map[string]*domain.FactoryStatement
}

func NewPlant() *Plant {
	return &Plant{
		Today:       1,
		Recipes:     make(map[string]*domain.Recipe),
		Active:      make(map[string]string),
		Ingredients: make(map[string]string),
		Rosters:     make(map[string]*domain.Roster),
		Jobs:        make(map[string]*domain.Job),
		Slips:       make(map[string]*domain.Slip),
		Samples:     make(map[string]*domain.Sample),
		Entries:     make(map[string]*domain.JobEntry),
		Statements:  make(map[string]*domain.FactoryStatement),
	}
}

func (p *Plant) Handle(c PlantCommand, stock PlantStock) Result {
	switch c.Op {
	case "advance":
		if c.Day <= p.Today || c.Day > domain.LastProductionDay {
			return outcome("stale")
		}
		p.Today = c.Day
		return Result{}
	case "recipe", "ingredient", "approve":
		return outcome(p.engineer(c.Command))
	case "shift":
		return outcome(p.roster(c.Command))
	case "plan":
		return outcome(p.planJob(c))
	case "slip":
		return outcome(p.issue(c))
	case "secure", "consume":
		return outcome(p.draw(c.Command, stock))
	case "store":
		return outcome(p.store(c.ID, stock))
	case "scrapplan", "start", "pause", "resume", "finish", "verdict":
		return outcome(p.production(c.Command))
	case "sample":
		return outcome(p.sample(c.Command))
	case "post":
		return outcome(p.postJob(c.Command))
	case "books":
		return outcome(p.seal(c.ID, c.Site))
	default:
		return p.plantQuery(c.Command)
	}
}

func (p *Plant) production(c Command) domain.Fault {
	j := p.Jobs[c.ID]
	if j == nil {
		return missing
	}
	r := p.Rosters[j.Shift]
	switch c.Op {
	case "scrapplan":
		return j.Cancel(c.Actor, r)
	case "start":
		return j.Start(c.Actor, *r, p.Today)
	case "pause":
		return j.Pause(c.Actor, r.Team, c.Kind, p.Today)
	case "resume":
		return j.Resume(c.Actor, r.Team, p.Today)
	case "finish":
		return j.Finish(c.Actor, r.Team, c.Units, c.Amount, p.Today)
	case "verdict":
		return j.Verdict(c.Actor, r.Team)
	default:
		return unknown
	}
}

func (p *Plant) sample(c Command) domain.Fault {
	if p.Samples[c.ID] != nil {
		return duplicate
	}
	j := p.Jobs[c.Ref]
	if j == nil {
		return missing
	}
	s := &domain.Sample{Job: c.Ref, Inspector: c.Actor, Tested: c.Units, Defects: c.Tax}
	if f := j.Sample(*s, p.Rosters[j.Shift].Team); f != "" {
		return f
	}
	p.Samples[c.ID] = s
	return ""
}
