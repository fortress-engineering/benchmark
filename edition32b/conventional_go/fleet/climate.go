package fleet

import "network/wire"

type reading struct {
	Trip             string
	Day, Temperature int
}

type climate struct {
	Count, Days, Excursions, Min, Max int
}

func (f *fleet) climate(id string) climate {
	var stats climate
	sampled := make(map[int]bool)
	for _, r := range f.Readings {
		if r.Trip != id {
			continue
		}
		if stats.Count == 0 || r.Temperature < stats.Min {
			stats.Min = r.Temperature
		}
		if stats.Count == 0 || r.Temperature > stats.Max {
			stats.Max = r.Temperature
		}
		if r.Temperature < 20 || r.Temperature > 80 {
			stats.Excursions++
		}
		sampled[r.Day] = true
		stats.Count++
	}
	stats.Days = len(sampled)
	return stats
}

func (f *fleet) monitor(c wire.Command) wire.Result {
	if c.Op == "climate" {
		if f.Trips[c.ID] == nil {
			return result("missing")
		}
		stats := f.climate(c.ID)
		return row(c.ID, stats.Count, stats.Days, stats.Excursions, stats.Min, stats.Max)
	}
	if _, ok := f.Readings[c.ID]; ok {
		return result("duplicate")
	}
	t := f.Trips[c.Ref]
	if t == nil {
		return result("missing")
	}
	if t.Status != "moving" {
		return result("conflict")
	}
	if c.Day < t.Departed || c.Day > f.Today || c.Amount < -500 || c.Amount > 800 {
		return result("invalid")
	}
	f.Readings[c.ID] = reading{Trip: c.Ref, Day: c.Day, Temperature: c.Amount}
	return result("ok")
}
