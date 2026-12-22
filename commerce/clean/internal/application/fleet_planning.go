package application

import "network/internal/domain"

func (f *Fleet) configure(c Command) domain.Fault {
	id := c.ID
	switch c.Op {
	case "terminal":
		if f.Terminals[id] != nil {
			return duplicate
		}
		t, err := domain.NewTerminal(c.Kind, c.Units)
		if err != "" {
			return err
		}
		f.Terminals[id] = t
	case "lane":
		if f.Lanes[id] != nil {
			return duplicate
		}
		if f.Terminals[c.Site] == nil || f.Terminals[c.Ref] == nil {
			return missing
		}
		l := &domain.Lane{Origin: c.Site, Destination: c.Ref, Days: c.Day, Toll: c.Amount, Distance: c.Tax}
		if !l.Valid() {
			return domain.Invalid
		}
		f.Lanes[id] = l
	case "embargo", "reopen":
		if f.Lanes[id] == nil {
			return missing
		}
		return f.Lanes[id].SetEmbargo(c.Op == "embargo")
	case "vehicle":
		if f.Vehicles[id] != nil {
			return duplicate
		}
		v := &domain.Vehicle{Kind: c.Kind, Payload: c.Units, Rate: c.Amount}
		if !v.Valid() {
			return domain.Invalid
		}
		f.Vehicles[id] = v
	case "ground", "restore":
		if f.Vehicles[id] == nil {
			return missing
		}
		return f.Vehicles[id].Ground(c.Op == "ground")
	case "license":
		if f.Drivers[id] != nil {
			return duplicate
		}
		d := &domain.Driver{Kind: c.Kind, Expiry: c.Day, Allowance: c.Units}
		if !d.Valid(f.Today) {
			return domain.Invalid
		}
		f.Drivers[id] = d
	default:
		return unknown
	}
	return ""
}

func (f *Fleet) plan(c FleetCommand) domain.Fault {
	if f.Trips[c.ID] != nil {
		return duplicate
	}
	l := f.Lanes[c.Ref]
	if l == nil {
		return missing
	}
	if l.Blocked {
		return "blocked"
	}
	v := f.Vehicles[c.Key]
	if v == nil {
		return missing
	}
	if v.Grounded {
		return "grounded"
	}
	d := f.Drivers[c.Actor]
	if d == nil {
		return missing
	}
	j := &domain.Journey{Lane: c.Ref, Truck: c.Key, Driver: c.Actor, Planned: c.Day}
	if err := f.Trips.Plan(j, *l, *d, f.Today); err != "" {
		return err
	}
	f.Trips[c.ID] = j
	return ""
}

func (f *Fleet) manifest(id string) domain.Manifest {
	loads := make(domain.Manifest)
	for key, c := range f.Cargo {
		if c.Trip == id && c.Status != "cancelled" {
			loads[key] = c
		}
	}
	return loads
}

func (f *Fleet) journey(c Command) domain.Fault {
	j := f.Trips[c.ID]
	if j == nil {
		return missing
	}
	l, v := f.Lanes[j.Lane], f.Vehicles[j.Truck]
	switch c.Op {
	case "withdraw":
		return j.Withdraw()
	case "depart":
		return f.Trips.Depart(j, c.Actor, f.Today, *l, *v, f.manifest(c.ID))
	case "arrive":
		return j.Arrive(c.Actor, f.Today, l.Days, f.manifest(c.ID))
	case "finish":
		return j.Finish(f.manifest(c.ID), *l, *v)
	}
	return unknown
}

func (f *Fleet) reading(c Command) domain.Fault {
	if _, exists := f.Readings[c.ID]; exists {
		return duplicate
	}
	j := f.Trips[c.Ref]
	if j == nil {
		return missing
	}
	r := domain.Reading{Trip: c.Ref, Day: c.Day, Temperature: c.Amount}
	if err := j.Record(r, f.Today); err != "" {
		return err
	}
	f.Readings[c.ID] = r
	return ""
}
