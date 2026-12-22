package main

import (
	"fmt"
	"network/decision"
	"network/wire"
	"strings"
)

func (f transport) read(c wire.Command) (wire.Result, bool) {
	id := c.ID
	j := f.Board.Trips[id]
	switch c.Op {
	case "path":
		p, d := f.Network.Path(c.Site, c.Ref, c.Kind)
		if d != decision.OK {
			return answer(d), true
		}
		return row(c.Site, "%d:%d:%d:%s", p.Days, p.Toll, p.KM, strings.Join(p.Lanes, ",")), true
	case "schedule":
		if l, s := f.Board.Schedule(id, f.Today); l != nil {
			return row(id, "%s:%d:%d:%d:%d", l.Kind, l.Expiry, l.Allowance, s.Peak, s.Next), true
		}
	case "trip":
		if j != nil {
			base := fmt.Sprintf("%s:%s:%s:%d:%d:%s", j.Lane, j.Truck, j.Driver, j.Planned, j.Due, j.Status)
			if c.Version == 1 {
				return row(id, "%s", base), true
			}
			return row(id, "%s:%d:%d:%d:%s", base, j.Weight(), j.Departed, j.Arrived, optional(j.Receiver)), true
		}
	case "climate":
		if j != nil {
			s := j.Climate()
			return row(id, "%d:%d:%d:%d:%d", s.Readings, s.DaysSampled, s.Excursions, s.Min, s.Max), true
		}
	case "handling":
		if t := f.Network.Terminals[id]; t != nil {
			used := t.Unloaded[c.Day]
			return row(id, "%d:%d:%d", t.Capacity, used, t.Capacity-used), true
		}
	case "cargo":
		if _, a := f.Board.Lookup(id); a != nil {
			return row(id, "%s:%s:%d:%d:%s:%d:%d:%d:%s:%s", f.Board.CargoTrip[id], a.SKU, a.Units, a.Weight(), a.Status, a.Damaged, a.Accepted, a.Discharge, optional(a.Checker), optional(a.Decision)), true
		}
	case "cost":
		if a, ok := f.Books.Charges[id]; ok {
			return row(id, "%d:%d:%d:%d:%d", a.Freight, a.LostValue, a.LateDays, a.DelayPenalty, a.Exposure()), true
		}
		if _, exists := f.Board.CargoTrip[id]; exists {
			return answer(decision.Conflict), true
		}
	case "economics":
		if a := f.Books.Trips[id]; a != nil {
			return row(id, "%d:%d:%d:%d:%d", a.Freight, a.Exposure, a.Filed, a.Recovered, a.Net()), true
		}
		if j != nil {
			return answer(decision.Conflict), true
		}
	case "statement":
		if s, ok := f.Books.Statements[id]; ok {
			base := fmt.Sprintf("%s:%d:%d:%d:%d", s.Terminal, s.Day, s.Count, s.Freight, s.Exposure)
			if c.Version == 1 {
				return row(id, "%s", base), true
			}
			return row(id, "%s:%d:%d:%d", base, s.Filed, s.Recovered, s.Net()), true
		}
	default:
		return wire.Result{}, false
	}
	return answer(decision.Missing), true
}
