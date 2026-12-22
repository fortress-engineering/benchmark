// Package haulage schedules crews and vehicles and controls freight in transit.
package haulage

import "network/decision"

type Board struct {
	Vehicles               map[string]*Vehicle
	Drivers                map[string]*License
	Trips                  map[string]*Journey
	CargoTrip, ReadingTrip map[string]string
}

func New() Board {
	return Board{map[string]*Vehicle{}, map[string]*License{}, map[string]*Journey{}, map[string]string{}, map[string]string{}}
}

type Vehicle struct {
	Kind          string
	Payload, Rate int
	Grounded      bool
}

func (b Board) Register(id, kind string, payload, rate int) decision.Code {
	if b.Vehicles[id] != nil {
		return decision.Duplicate
	}
	if (kind != "dry" && kind != "cold") || payload < 1 || payload > 1000000 || rate < 1 || rate > 1000000 {
		return decision.Invalid
	}
	b.Vehicles[id] = &Vehicle{Kind: kind, Payload: payload, Rate: rate}
	return decision.OK
}
func (v *Vehicle) Ground(ground bool) decision.Code {
	if v == nil {
		return decision.Missing
	}
	if v.Grounded == ground {
		return decision.Conflict
	}
	v.Grounded = ground
	return decision.OK
}

type License struct {
	Kind              string
	Expiry, Allowance int
}

func (b Board) License(id, kind string, expiry, allowance, today int) decision.Code {
	if b.Drivers[id] != nil {
		return decision.Duplicate
	}
	if (kind != "local" && kind != "long") || expiry < today || expiry > 365000 || allowance < 1 || allowance > 1000000 {
		return decision.Invalid
	}
	b.Drivers[id] = &License{kind, expiry, allowance}
	return decision.OK
}

type Assignment struct {
	Lane, Truck, Driver string
	Planned             int
}

// Leg contains the terms in force at booking. An embargo is checked
// separately at departure, without rewriting booked commitments.
type Leg struct {
	Origin, Destination         string
	Days, KM, Toll, UnloadLimit int
	Cold                        bool
}

func (b Board) Plan(id string, a Assignment, leg *Leg, blocked bool, today int) decision.Code {
	if b.Trips[id] != nil {
		return decision.Duplicate
	}
	if leg == nil {
		return decision.Missing
	}
	if blocked {
		return "blocked"
	}
	v := b.Vehicles[a.Truck]
	if v == nil {
		return decision.Missing
	}
	if v.Grounded {
		return "grounded"
	}
	d := b.Drivers[a.Driver]
	if d == nil {
		return decision.Missing
	}
	if a.Planned < today {
		return "late"
	}
	due := a.Planned + leg.Days
	if due > 365000 {
		return decision.Invalid
	}
	if (d.Kind == "local" && leg.KM > 300) || d.Expiry < due {
		return "license"
	}
	for _, j := range b.Trips {
		if j.Status != "cancelled" && (j.Truck == a.Truck || j.Driver == a.Driver) && j.Planned <= due && a.Planned <= j.Due {
			return "busy"
		}
	}
	calendar := b.calendar(a.Driver, today)
	calendar.book(a.Planned, leg.KM)
	if calendar.Peak > d.Allowance {
		return "hours"
	}
	b.Trips[id] = &Journey{Assignment: a, Leg: *leg, Due: due, Status: "planned", Manifest: map[string]*Cargo{}, Log: map[string]Sample{}}
	return decision.OK
}

func (j *Journey) Withdraw() decision.Code {
	if j == nil {
		return decision.Missing
	}
	if j.Status != "planned" {
		return decision.Conflict
	}
	if j.Weight() != 0 {
		return "busy"
	}
	j.Status = "cancelled"
	return decision.OK
}

type Calendar struct {
	Peak, Next  int
	byWindowEnd map[int]int
}

// A departure contributes to seven windows, even when bookings are
// inserted out of order. Later delays have no effect on these windows.
func (c *Calendar) book(day, km int) {
	for end := day; end < day+7; end++ {
		c.byWindowEnd[end] += km
		c.Peak = max(c.Peak, c.byWindowEnd[end])
	}
}
func (b Board) calendar(driver string, today int) Calendar {
	c := Calendar{byWindowEnd: map[int]int{}}
	for _, j := range b.Trips {
		if j.Driver != driver || j.Status == "cancelled" {
			continue
		}
		c.book(j.Planned, j.KM)
		if j.Status == "planned" && j.Planned >= today && (c.Next == 0 || j.Planned < c.Next) {
			c.Next = j.Planned
		}
	}
	return c
}
func (b Board) Schedule(driver string, today int) (*License, Calendar) {
	return b.Drivers[driver], b.calendar(driver, today)
}
