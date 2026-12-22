package depot

import "network/application"

type Shift struct {
	Site, Technician         string
	Day, Capacity, Remaining int
}

func (d *Depot) Bench(id, site string, day, slots int, actor string) application.Status {
	if d.Shifts[id] != nil {
		return application.Duplicate
	}
	if day < d.Today || day > lastDay || !positive(slots) {
		return application.Invalid
	}
	for _, s := range d.Shifts {
		if s.Day == day && s.Technician == actor {
			return application.Duplicate
		}
	}
	d.Shifts[id] = &Shift{Site: site, Technician: actor, Day: day, Capacity: slots, Remaining: slots}
	return application.OK
}

func (d *Depot) Schedule(id, shift string) application.Status {
	t := d.Tickets[id]
	if s := t.require("accepted"); s != application.OK {
		return s
	}
	return d.assign(t, shift)
}

func (d *Depot) Reschedule(id, shift string) application.Status {
	t := d.Tickets[id]
	if s := t.require("scheduled"); s != application.OK {
		return s
	}
	for _, line := range t.Parts {
		p := d.Parts[line]
		if p.Status == "held" || p.Status == "installed" {
			return application.Conflict
		}
	}
	if shift == t.Visit {
		return application.Invalid
	}
	return d.assign(t, shift)
}

func (d *Depot) assign(t *Ticket, shift string) application.Status {
	s := d.Shifts[shift]
	if s == nil {
		return application.Missing
	}
	if s.Site != t.Site {
		return "mismatch"
	}
	if s.Technician == t.Owner {
		return application.Forbidden
	}
	if s.Day < d.Today {
		return "late"
	}
	if s.Remaining == 0 {
		return "capacity"
	}
	if t.Visit != "" {
		d.Shifts[t.Visit].Remaining++
	}
	s.Remaining--
	t.Visit, t.Status = shift, "scheduled"
	return application.OK
}
