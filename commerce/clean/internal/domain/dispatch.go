package domain

const LastFleetDay = 365000

type Vehicle struct {
	Kind          string
	Payload, Rate int
	Grounded      bool
}

func (v Vehicle) Valid() bool {
	return validLoadKind(v.Kind) && v.Payload >= 1 && v.Payload <= 1_000_000 && v.Rate >= 1 && v.Rate <= 1_000_000
}

func (v *Vehicle) Ground(grounded bool) Fault {
	if v.Grounded == grounded {
		return Conflict
	}
	v.Grounded = grounded
	return ""
}

type Driver struct {
	Kind              string
	Expiry, Allowance int
}

func (d Driver) Valid(today int) bool {
	return (d.Kind == "local" || d.Kind == "long") && d.Expiry >= today && d.Expiry <= LastFleetDay && d.Allowance >= 1 && d.Allowance <= 1_000_000
}

type Journey struct {
	Lane, Truck, Driver, Status string
	Planned, Due, Distance      int
	Weight, Departed, Arrived   int
	Receiver                    string
	Climate                     Climate
	Freight                     int
}

type DispatchCalendar map[string]*Journey
type DriverSchedule struct {
	Driver
	Peak, Next int
}

// Each commitment contributes to exactly seven windows, indexed by
// their final day. This also covers bookings inserted out of order.
func (calendar DispatchCalendar) Schedule(id string, driver Driver, today int, proposal *Journey) DriverSchedule {
	s := DriverSchedule{Driver: driver}
	totals := make(map[int]int)
	count := func(j *Journey) {
		for end := j.Planned; end < j.Planned+7; end++ {
			totals[end] += j.Distance
			s.Peak = max(s.Peak, totals[end])
		}
		if j.Status == "planned" && j.Planned >= today && (s.Next == 0 || j.Planned < s.Next) {
			s.Next = j.Planned
		}
	}
	for _, j := range calendar {
		if j.Driver == id && j.Status != "cancelled" {
			count(j)
		}
	}
	if proposal != nil {
		count(proposal)
	}
	return s
}

func (calendar DispatchCalendar) Plan(j *Journey, lane Lane, d Driver, today int) Fault {
	if j.Planned < today {
		return "late"
	}
	j.Due, j.Distance = j.Planned+lane.Days, lane.Distance
	if j.Due > LastFleetDay {
		return Invalid
	}
	if (d.Kind == "local" && j.Distance > 300) || j.Due > d.Expiry {
		return "license"
	}
	for _, other := range calendar {
		if other.Status == "cancelled" || (other.Truck != j.Truck && other.Driver != j.Driver) {
			continue
		}
		if j.Planned <= other.Due && other.Planned <= j.Due {
			return "busy"
		}
	}
	if calendar.Schedule(j.Driver, d, today, j).Peak > d.Allowance {
		return "hours"
	}
	j.Status = "planned"
	return ""
}

func (j *Journey) Withdraw() Fault {
	if j.Status != "planned" {
		return Conflict
	}
	if j.Weight != 0 {
		return "busy"
	}
	j.Status = "cancelled"
	return ""
}

func (calendar DispatchCalendar) Depart(j *Journey, actor string, today int, lane Lane, truck Vehicle, loads Manifest) Fault {
	if j.Status != "planned" {
		return Conflict
	}
	if actor != j.Driver {
		return Forbidden
	}
	if today < j.Planned {
		return "early"
	}
	if lane.Blocked {
		return "blocked"
	}
	if truck.Grounded {
		return "grounded"
	}
	for _, other := range calendar {
		if other.Status == "moving" && (other.Driver == j.Driver || other.Truck == j.Truck) {
			return "busy"
		}
	}
	if len(loads) == 0 {
		return "empty"
	}
	for _, c := range loads {
		if c.Status != "loaded" {
			return Waiting
		}
	}
	j.Status, j.Departed = "moving", today
	return ""
}

func (j *Journey) Arrive(actor string, today, transit int, loads Manifest) Fault {
	if j.Status != "moving" {
		return Conflict
	}
	if actor == j.Driver {
		return Forbidden
	}
	if today < j.Departed+transit {
		return "early"
	}
	for _, c := range loads {
		if c.Kind == "cold" && !j.Climate.Covers(j.Departed, today) {
			return "gap"
		}
	}
	j.Status, j.Arrived, j.Receiver = "arrived", today, actor
	for _, c := range loads {
		c.Status = "awaiting"
	}
	return ""
}
