package fleet

import (
	"slices"

	"network/wire"
)

func (f *fleet) finish(t *trip) wire.Result {
	if t.Status != "arrived" {
		return result("conflict")
	}
	var active []string
	for _, id := range t.Manifest {
		switch f.Cargo[id].Status {
		case "cancelled":
			continue
		case "lost", "stocked":
			active = append(active, id)
		default:
			return result("waiting")
		}
	}
	l := f.Lanes[t.Lane]
	t.Freight = l.Toll + l.Distance*f.Trucks[t.Truck].Rate
	slices.Sort(active)
	// Cumulative floors assign all rounding remainders deterministically.
	weight, allocated := 0, 0
	for _, id := range active {
		item := f.Cargo[id]
		weight += item.Weight
		total := t.Freight * weight / t.Weight
		item.Freight = total - allocated
		allocated = total
	}
	t.Status = "complete"
	return result("ok")
}

type loss struct{ value, days, penalty int }

func (item *cargo) loss() loss {
	days := max(0, item.Discharge-item.Promised)
	return loss{
		value:   item.Price * (item.Units - item.Accepted),
		days:    days,
		penalty: item.Price * item.Accepted * min(20, days) / 100,
	}
}
func (l loss) exposure() int { return l.value + l.penalty }

type totals struct {
	Freight, Exposure, Filed, Recovered int
}

func (e totals) net() int { return e.Freight + e.Exposure - e.Recovered }

func (f *fleet) economics(t *trip) totals {
	e := totals{Freight: t.Freight}
	for _, id := range t.Manifest {
		item := f.Cargo[id]
		if item.Status == "cancelled" {
			continue
		}
		e.Exposure += item.loss().exposure()
		if claim := f.Claims[item.Claim]; claim != nil {
			e.Filed += claim.Amount
			e.Recovered += claim.Recovered
		}
	}
	return e
}

type statement struct {
	Terminal   string
	Day, Count int
	totals
}

func (f *fleet) report(c wire.Command) wire.Result {
	s, exists := f.Statements[c.ID]
	if c.Op == "statement" {
		if !exists {
			return result("missing")
		}
		if c.Version == 1 {
			return row(c.ID, s.Terminal, s.Day, s.Count, s.Freight, s.Exposure)
		}
		return row(c.ID, s.Terminal, s.Day, s.Count, s.Freight, s.Exposure, s.Filed, s.Recovered, s.net())
	}
	if exists {
		return result("duplicate")
	}
	if f.Terminals[c.Ref] == nil {
		return result("missing")
	}
	s = statement{Terminal: c.Ref, Day: f.Today}
	for _, t := range f.Trips {
		if t.Status != "complete" || f.Lanes[t.Lane].To != c.Ref {
			continue
		}
		e := f.economics(t)
		s.Count++
		s.Freight += e.Freight
		s.Exposure += e.Exposure
		s.Filed += e.Filed
		s.Recovered += e.Recovered
	}
	f.Statements[c.ID] = s
	return result("ok")
}
