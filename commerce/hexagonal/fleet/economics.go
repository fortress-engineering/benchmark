package fleet

import (
	"network/application"
	"slices"
)

type Cost struct {
	Freight, LostValue, LateDays, Penalty int
}

func (c Cost) Exposure() int { return c.LostValue + c.Penalty }

func (f *Fleet) Finish(id string) application.Status {
	t := f.Trips[id]
	if s := t.require("arrived"); s != application.OK {
		return s
	}
	for _, key := range t.Manifest {
		switch f.Cargo[key].Status {
		case "cancelled", "lost", "stocked":
		default:
			return application.Waiting
		}
	}
	l := f.Lanes[t.Lane]
	t.Freight = l.Toll + l.Distance*f.Trucks[t.Truck].Rate
	slices.Sort(t.Manifest)
	weight, allocated := 0, 0
	for _, key := range t.Manifest {
		c := f.Cargo[key]
		if c.Status == "cancelled" {
			continue
		}
		weight += c.Weight
		share := t.Freight * weight / t.Weight
		c.Freight = share - allocated
		allocated = share
	}
	t.Status = "complete"
	return application.OK
}

func (f *Fleet) Cost(id string) (Cost, application.Status) {
	c := f.Cargo[id]
	if c == nil {
		return Cost{}, application.Missing
	}
	if c.Status == "cancelled" || f.Trips[c.Trip].Status != "complete" {
		return Cost{}, application.Conflict
	}
	days := max(0, c.Discharge-c.Promised)
	return Cost{Freight: c.Freight, LostValue: (c.Units - c.Accepted) * c.Value, LateDays: days,
		Penalty: c.Accepted * c.Value * min(20, days) / 100}, application.OK
}

type Totals struct {
	Freight, Exposure, Filed, Recovered int
}

func (t Totals) NetCost() int { return t.Freight + t.Exposure - t.Recovered }

func (f *Fleet) Economics(id string) (Totals, application.Status) {
	t := f.Trips[id]
	if s := t.require("complete"); s != application.OK {
		return Totals{}, s
	}
	totals := Totals{Freight: t.Freight}
	for _, key := range t.Manifest {
		c := f.Cargo[key]
		if c.Status == "cancelled" {
			continue
		}
		cost, _ := f.Cost(key)
		totals.Exposure += cost.Exposure()
		if claim := f.Claims[c.Claim]; claim != nil {
			totals.Filed += claim.Amount
			totals.Recovered += claim.Recovered
		}
	}
	return totals, application.OK
}

type Statement struct {
	Terminal   string
	Day, Count int
	Totals
}

func (f *Fleet) Seal(id, terminal string) application.Status {
	if _, ok := f.Statements[id]; ok {
		return application.Duplicate
	}
	if f.Terminals[terminal] == nil {
		return application.Missing
	}
	s := Statement{Terminal: terminal, Day: f.Today}
	for key, t := range f.Trips {
		if t.Status != "complete" || f.Lanes[t.Lane].Destination != terminal {
			continue
		}
		totals, _ := f.Economics(key)
		s.Count++
		s.Freight += totals.Freight
		s.Exposure += totals.Exposure
		s.Filed += totals.Filed
		s.Recovered += totals.Recovered
	}
	f.Statements[id] = s
	return application.OK
}
