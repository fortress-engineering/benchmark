package supply

import "network/application"

type Appointment struct {
	Site                     string
	Day, Capacity, Remaining int
}

func (o *Office) Slot(id, site string, day, units int) application.Status {
	if o.Appointments[id] != nil {
		return application.Duplicate
	}
	if day < o.Today || units <= 0 {
		return application.Invalid
	}
	for _, a := range o.Appointments {
		if a.Site == site && a.Day == day {
			return application.Duplicate
		}
	}
	o.Appointments[id] = &Appointment{Site: site, Day: day, Capacity: units, Remaining: units}
	return application.OK
}

func (o *Office) Book(id, purchase, slot string, units int) application.Status {
	if o.Consignments[id] != nil {
		return application.Duplicate
	}
	p := o.Purchases[purchase]
	if p == nil {
		return application.Missing
	}
	if p.Status != "ordered" {
		return application.Conflict
	}
	a := o.Appointments[slot]
	if a == nil {
		return application.Missing
	}
	if a.Site != p.Site {
		return "mismatch"
	}
	if a.Day < o.Today {
		return "late"
	}
	if units <= 0 {
		return application.Invalid
	}
	if units > p.Units-p.Planned {
		return application.Shortage
	}
	if units > a.Remaining {
		return "capacity"
	}
	o.Consignments[id] = &Consignment{Purchase: purchase, Appointment: slot, Units: units, Amounts: p.allocation(units), Status: "scheduled"}
	p.Planned += units
	a.Remaining -= units
	return application.OK
}
