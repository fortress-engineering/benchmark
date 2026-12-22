package fleet

import "network/wire"

type truck struct {
	Kind          string
	Payload, Rate int
	Grounded      bool
}

type driver struct {
	Kind              string
	Expiry, Allowance int
}

func (f *fleet) resources(c wire.Command) wire.Result {
	switch c.Op {
	case "vehicle":
		if f.Trucks[c.ID] != nil {
			return result("duplicate")
		}
		if !validKind(c.Kind) || !positive(c.Units) || !positive(c.Amount) {
			return result("invalid")
		}
		f.Trucks[c.ID] = &truck{Kind: c.Kind, Payload: c.Units, Rate: c.Amount}
	case "ground", "restore":
		v := f.Trucks[c.ID]
		if v == nil {
			return result("missing")
		}
		ground := c.Op == "ground"
		if v.Grounded == ground {
			return result("conflict")
		}
		v.Grounded = ground
	case "license":
		if f.Drivers[c.ID] != nil {
			return result("duplicate")
		}
		if c.Kind != "local" && c.Kind != "long" || c.Day < f.Today || c.Day > lastDay || !positive(c.Units) {
			return result("invalid")
		}
		f.Drivers[c.ID] = &driver{Kind: c.Kind, Expiry: c.Day, Allowance: c.Units}
	case "schedule":
		d := f.Drivers[c.ID]
		if d == nil {
			return result("missing")
		}
		peak, next := f.schedule(c.ID, nil)
		return row(c.ID, d.Kind, d.Expiry, d.Allowance, peak, next)
	}
	return result("ok")
}

// Charge each departure to the seven windows containing it, indexed by
// their last day. This also covers bookings inserted between future runs.
func (f *fleet) schedule(driverID string, proposal *trip) (peak, next int) {
	totals := make(map[int]int)
	add := func(t *trip) {
		for end := t.Planned; end < t.Planned+7; end++ {
			totals[end] += f.Lanes[t.Lane].Distance
			peak = max(peak, totals[end])
		}
	}
	for _, t := range f.Trips {
		if t.Driver != driverID || t.Status == "cancelled" {
			continue
		}
		add(t)
		if t.Status == "planned" && t.Planned >= f.Today && (next == 0 || t.Planned < next) {
			next = t.Planned
		}
	}
	if proposal != nil {
		add(proposal)
	}
	return peak, next
}

func (f *fleet) plan(c wire.Command) wire.Result {
	if f.Trips[c.ID] != nil {
		return result("duplicate")
	}
	l := f.Lanes[c.Ref]
	if l == nil {
		return result("missing")
	}
	if l.Blocked {
		return result("blocked")
	}
	v := f.Trucks[c.Key]
	if v == nil {
		return result("missing")
	}
	if v.Grounded {
		return result("grounded")
	}
	d := f.Drivers[c.Actor]
	if d == nil {
		return result("missing")
	}
	if c.Day < f.Today {
		return result("late")
	}
	due := c.Day + l.Days
	if due > lastDay {
		return result("invalid")
	}
	if d.Kind == "local" && l.Distance > 300 || d.Expiry < due {
		return result("license")
	}
	for _, other := range f.Trips {
		if other.Status == "cancelled" || other.Truck != c.Key && other.Driver != c.Actor {
			continue
		}
		if c.Day <= other.Due && other.Planned <= due {
			return result("busy")
		}
	}
	t := &trip{Lane: c.Ref, Truck: c.Key, Driver: c.Actor, Planned: c.Day, Due: due, Status: "planned"}
	if peak, _ := f.schedule(c.Actor, t); peak > d.Allowance {
		return result("hours")
	}
	f.Trips[c.ID] = t
	return result("ok")
}
