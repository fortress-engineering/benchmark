package receiving

import "network/decision"

type Appointment struct {
	Site                     string
	Day, Capacity, Remaining int
}
type Schedule struct {
	Purchases map[string]*Purchase
	Windows   map[string]*Appointment
	Loads     map[string]*Consignment
}

func New() Schedule {
	return Schedule{Purchases: map[string]*Purchase{}, Windows: map[string]*Appointment{}, Loads: map[string]*Consignment{}}
}

func (s Schedule) Open(id, site string, day, capacity, today int) decision.Code {
	if s.Windows[id] != nil {
		return decision.Duplicate
	}
	if day < today || capacity <= 0 {
		return decision.Invalid
	}
	for _, w := range s.Windows {
		if w.Site == site && w.Day == day {
			return decision.Duplicate
		}
	}
	s.Windows[id] = &Appointment{Site: site, Day: day, Capacity: capacity, Remaining: capacity}
	return decision.OK
}

func (s Schedule) Book(id, purchase, slot string, units, today int) decision.Code {
	if s.Loads[id] != nil {
		return decision.Duplicate
	}
	p, w := s.Purchases[purchase], s.Windows[slot]
	if d := p.ordered(); d != decision.OK {
		return d
	}
	if w == nil {
		return decision.Missing
	}
	if w.Site != p.Site {
		return "mismatch"
	}
	if w.Day < today {
		return "late"
	}
	if units <= 0 {
		return decision.Invalid
	}
	if units > p.Units-p.Planned {
		return "shortage"
	}
	if units > w.Remaining {
		return "capacity"
	}
	w.Remaining -= units
	gross, tax := p.allocate(units)
	s.Loads[id] = &Consignment{Purchase: purchase, Appointment: slot, Units: units, Gross: gross, Tax: tax, Status: "scheduled"}
	return decision.OK
}
