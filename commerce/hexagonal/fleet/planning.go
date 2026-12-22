package fleet

import (
	"network/application"
	"slices"
)

type Truck struct {
	Kind           string
	Capacity, Rate int
	Grounded       bool
}

type Driver struct {
	Kind              string
	Expiry, Allowance int
}

type Trip struct {
	Lane, Truck, Driver, Status string
	Planned, Due, Weight        int
	Manifest                    []string
	Departed, Arrived           int
	Receiver                    string
	Freight                     int
}

func (t *Trip) require(status string) application.Status {
	if t == nil {
		return application.Missing
	}
	if t.Status != status {
		return application.Conflict
	}
	return application.OK
}

func (f *Fleet) Vehicle(id, kind string, capacity, rate int) application.Status {
	if f.Trucks[id] != nil {
		return application.Duplicate
	}
	if !validKind(kind) || !positive(capacity) || !positive(rate) {
		return application.Invalid
	}
	f.Trucks[id] = &Truck{Kind: kind, Capacity: capacity, Rate: rate}
	return application.OK
}

func (f *Fleet) Ground(id string, grounded bool) application.Status {
	t := f.Trucks[id]
	if t == nil {
		return application.Missing
	}
	if t.Grounded == grounded {
		return application.Conflict
	}
	t.Grounded = grounded
	return application.OK
}

func (f *Fleet) License(id, kind string, expiry, allowance int) application.Status {
	if f.Drivers[id] != nil {
		return application.Duplicate
	}
	if kind != "local" && kind != "long" || expiry < f.Today || expiry > lastDay || !positive(allowance) {
		return application.Invalid
	}
	f.Drivers[id] = &Driver{Kind: kind, Expiry: expiry, Allowance: allowance}
	return application.OK
}

type Schedule struct {
	Driver
	Peak, Next int
}

// A window with maximal distance can end at a departure. Include both
// earlier and later bookings when inserting a candidate out of order.
func (f *Fleet) Schedule(id string, candidate *Trip) (Schedule, application.Status) {
	d := f.Drivers[id]
	if d == nil {
		return Schedule{}, application.Missing
	}
	s := Schedule{Driver: *d}
	var trips []*Trip
	for _, t := range f.Trips {
		if t.Driver != id || t.Status == "cancelled" {
			continue
		}
		trips = append(trips, t)
		if t.Status == "planned" && t.Planned >= f.Today && (s.Next == 0 || t.Planned < s.Next) {
			s.Next = t.Planned
		}
	}
	if candidate != nil {
		trips = append(trips, candidate)
	}
	slices.SortFunc(trips, func(a, b *Trip) int { return a.Planned - b.Planned })
	start, total := 0, 0
	for _, t := range trips {
		total += f.Lanes[t.Lane].Distance
		for t.Planned-trips[start].Planned >= 7 {
			total -= f.Lanes[trips[start].Lane].Distance
			start++
		}
		s.Peak = max(s.Peak, total)
	}
	return s, application.OK
}

func (f *Fleet) Plan(id, lane, truck, driver string, day int) application.Status {
	if f.Trips[id] != nil {
		return application.Duplicate
	}
	l, v, d := f.Lanes[lane], f.Trucks[truck], f.Drivers[driver]
	if l == nil {
		return application.Missing
	}
	if l.Blocked {
		return "blocked"
	}
	if v == nil {
		return application.Missing
	}
	if v.Grounded {
		return "grounded"
	}
	if d == nil {
		return application.Missing
	}
	if day < f.Today {
		return "late"
	}
	due := day + l.Days
	if due > lastDay {
		return application.Invalid
	}
	if d.Kind == "local" && l.Distance > 300 || due > d.Expiry {
		return "license"
	}
	for _, t := range f.Trips {
		if t.Status != "cancelled" && (t.Driver == driver || t.Truck == truck) && day <= t.Due && due >= t.Planned {
			return "busy"
		}
	}
	t := &Trip{Lane: lane, Truck: truck, Driver: driver, Planned: day, Due: due, Status: "planned"}
	if s, _ := f.Schedule(driver, t); s.Peak > d.Allowance {
		return "hours"
	}
	f.Trips[id] = t
	return application.OK
}

func (f *Fleet) Withdraw(id string) application.Status {
	t := f.Trips[id]
	if s := t.require("planned"); s != application.OK {
		return s
	}
	if t.Weight != 0 {
		return "busy"
	}
	t.Status = "cancelled"
	return application.OK
}
