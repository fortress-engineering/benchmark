package host

import (
	"strings"

	"network/application"
	"network/fleet"
	"network/wire"
)

func fleetView(f *fleet.Fleet, c wire.Command) wire.Result {
	id := c.ID
	switch c.Op {
	case "path":
		p, s := f.Path(c.Site, c.Ref, c.Kind)
		if s != application.OK {
			return reply(s)
		}
		return row(c.Site, p.Days, p.Toll, p.Distance, strings.Join(p.Lanes, ","))
	case "schedule":
		d, s := f.Schedule(id, nil)
		if s != application.OK {
			return reply(s)
		}
		return row(id, d.Kind, d.Expiry, d.Allowance, d.Peak, d.Next)
	case "trip":
		if t := f.Trips[id]; t != nil {
			fields := []any{t.Lane, t.Truck, t.Driver, t.Planned, t.Due, t.Status}
			if c.Version != 1 {
				fields = append(fields, t.Weight, t.Departed, t.Arrived, t.Receiver)
			}
			return row(id, fields...)
		}
	case "climate":
		m, s := f.Climate(id)
		if s != application.OK {
			return reply(s)
		}
		return row(id, m.Readings, m.Days, m.Excursions, m.Min, m.Max)
	case "handling":
		if t := f.Terminals[id]; t != nil {
			n := t.Unloaded[c.Day]
			return row(id, t.Capacity, n, t.Capacity-n)
		}
	case "cargo":
		if a := f.Cargo[id]; a != nil {
			return row(id, a.Trip, a.SKU, a.Units, a.Weight, a.Status, a.Damaged, a.Accepted, a.Discharge, a.Checker, a.Decision)
		}
	case "cost":
		a, s := f.Cost(id)
		if s != application.OK {
			return reply(s)
		}
		return row(id, a.Freight, a.LostValue, a.LateDays, a.Penalty, a.Exposure())
	case "economics":
		a, s := f.Economics(id)
		if s != application.OK {
			return reply(s)
		}
		return row(id, a.Freight, a.Exposure, a.Filed, a.Recovered, a.NetCost())
	case "statement":
		if a, ok := f.Statements[id]; ok {
			fields := []any{a.Terminal, a.Day, a.Count, a.Freight, a.Exposure}
			if c.Version != 1 {
				fields = append(fields, a.Filed, a.Recovered, a.NetCost())
			}
			return row(id, fields...)
		}
	}
	return reply(application.Missing)
}
