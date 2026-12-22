// Package fleet owns transport commitments, custody and freight liability.
package fleet

import "network/application"

type Fleet struct {
	Today      int
	Terminals  map[string]*Terminal
	Lanes      map[string]*Lane
	Trucks     map[string]*Truck
	Drivers    map[string]*Driver
	Trips      map[string]*Trip
	Cargo      map[string]*Cargo
	Readings   map[string]Reading
	Claims     map[string]*Claim
	Statements map[string]Statement
}

func New() *Fleet {
	return &Fleet{
		Today:      1,
		Terminals:  make(map[string]*Terminal),
		Lanes:      make(map[string]*Lane),
		Trucks:     make(map[string]*Truck),
		Drivers:    make(map[string]*Driver),
		Trips:      make(map[string]*Trip),
		Cargo:      make(map[string]*Cargo),
		Readings:   make(map[string]Reading),
		Claims:     make(map[string]*Claim),
		Statements: make(map[string]Statement),
	}
}

const lastDay = 365000

func (f *Fleet) Advance(day int) application.Status {
	if day <= f.Today || day > lastDay {
		return "stale"
	}
	f.Today = day
	return application.OK
}

type Terminal struct {
	Kind     string
	Capacity int
	Unloaded map[int]int
}

type Lane struct {
	Origin, Destination  string
	Days, Toll, Distance int
	Blocked              bool
}

func validKind(kind string) bool { return kind == "dry" || kind == "cold" }
func positive(n int) bool        { return n >= 1 && n <= 1000000 }

func (f *Fleet) AddTerminal(id, kind string, capacity int) application.Status {
	if f.Terminals[id] != nil {
		return application.Duplicate
	}
	if !validKind(kind) || !positive(capacity) {
		return application.Invalid
	}
	f.Terminals[id] = &Terminal{Kind: kind, Capacity: capacity, Unloaded: make(map[int]int)}
	return application.OK
}

func (f *Fleet) AddLane(id, from, to string, days, toll, distance int) application.Status {
	if f.Lanes[id] != nil {
		return application.Duplicate
	}
	if f.Terminals[from] == nil || f.Terminals[to] == nil {
		return application.Missing
	}
	if from == to || days < 1 || days > 60 || !positive(toll) || distance < 1 || distance > 10000 {
		return application.Invalid
	}
	f.Lanes[id] = &Lane{Origin: from, Destination: to, Days: days, Toll: toll, Distance: distance}
	return application.OK
}

func (f *Fleet) SetEmbargo(id string, blocked bool) application.Status {
	lane := f.Lanes[id]
	if lane == nil {
		return application.Missing
	}
	if lane.Blocked == blocked {
		return application.Conflict
	}
	lane.Blocked = blocked
	return application.OK
}
