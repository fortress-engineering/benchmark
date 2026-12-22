package fleet

import "network/application"

type Reading struct {
	Trip             string
	Day, Temperature int
}

type Climate struct {
	Readings, Days, Excursions, Min, Max int
}

func (f *Fleet) Record(id, trip string, day, temp int) application.Status {
	if _, ok := f.Readings[id]; ok {
		return application.Duplicate
	}
	t := f.Trips[trip]
	if s := t.require("moving"); s != application.OK {
		return s
	}
	if day < t.Departed || day > f.Today || temp < -500 || temp > 800 {
		return application.Invalid
	}
	f.Readings[id] = Reading{Trip: trip, Day: day, Temperature: temp}
	return application.OK
}

func (f *Fleet) Climate(trip string) (Climate, application.Status) {
	if f.Trips[trip] == nil {
		return Climate{}, application.Missing
	}
	var c Climate
	days := make(map[int]bool)
	for _, r := range f.Readings {
		if r.Trip != trip {
			continue
		}
		days[r.Day] = true
		if c.Readings == 0 || r.Temperature < c.Min {
			c.Min = r.Temperature
		}
		if c.Readings == 0 || r.Temperature > c.Max {
			c.Max = r.Temperature
		}
		if r.Temperature < 20 || r.Temperature > 80 {
			c.Excursions++
		}
		c.Readings++
	}
	c.Days = len(days)
	return c, application.OK
}

func (f *Fleet) Test(id, actor, decision string) application.Status {
	c := f.Cargo[id]
	if s := c.require("quarantined"); s != application.OK {
		return s
	}
	t := f.Trips[c.Trip]
	if actor == c.Checker || actor == t.Receiver || actor == t.Driver {
		return application.Forbidden
	}
	switch decision {
	case "salvage":
		c.accept(c.Units - c.Damaged)
	case "destroy":
		c.accept(0)
	default:
		return application.Invalid
	}
	c.Decision, c.Tester = decision, actor
	return application.OK
}
