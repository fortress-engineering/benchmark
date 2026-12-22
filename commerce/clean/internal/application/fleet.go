package application

import "network/internal/domain"

type FleetCommand struct {
	Command
	Key string
}

type FreightStock interface {
	Reserve(id, site, sku string, units int) domain.Fault
	Dispatch(id string) domain.Fault
	Receive(id, site, sku string, units int) domain.Fault
}

type Fleet struct {
	Today int
	domain.RoadNetwork
	Vehicles   map[string]*domain.Vehicle
	Drivers    map[string]*domain.Driver
	Trips      domain.DispatchCalendar
	Cargo      map[string]*domain.Cargo
	Readings   map[string]domain.Reading
	Claims     map[string]*domain.FreightClaim
	Statements map[string]*domain.FreightStatement
}

func NewFleet() *Fleet {
	return &Fleet{
		Today:       1,
		RoadNetwork: domain.RoadNetwork{Terminals: make(map[string]*domain.Terminal), Lanes: make(map[string]*domain.Lane)},
		Vehicles:    make(map[string]*domain.Vehicle),
		Drivers:     make(map[string]*domain.Driver),
		Trips:       make(domain.DispatchCalendar),
		Cargo:       make(map[string]*domain.Cargo),
		Readings:    make(map[string]domain.Reading),
		Claims:      make(map[string]*domain.FreightClaim),
		Statements:  make(map[string]*domain.FreightStatement),
	}
}

func (f *Fleet) Handle(c FleetCommand, stock FreightStock) Result {
	switch c.Op {
	case "advance":
		if c.Day <= f.Today || c.Day > domain.LastFleetDay {
			return outcome("stale")
		}
		f.Today = c.Day
		return Result{}
	case "terminal", "lane", "embargo", "reopen", "license", "vehicle", "ground", "restore":
		return outcome(f.configure(c.Command))
	case "run":
		return outcome(f.plan(c))
	case "withdraw", "depart", "arrive", "finish":
		return outcome(f.journey(c.Command))
	case "reading":
		return outcome(f.reading(c.Command))
	case "freight":
		return outcome(f.book(c.Command))
	case "cancel", "commit", "reserve", "load", "receive", "unload", "test":
		return outcome(f.custody(c.Command, stock))
	case "claim", "settle":
		return outcome(f.insurance(c.Command))
	case "seal":
		return outcome(f.seal(c.ID, c.Ref))
	default:
		return f.report(c.Command)
	}
}
