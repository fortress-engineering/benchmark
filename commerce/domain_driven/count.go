package main

import (
	"network/counting"
	"network/decision"
	"network/wire"
)

func init() { wire.Register("count", count) }

type countOffice struct {
	Today   int
	Program counting.Program
}

func count(previous []byte, c wire.Command, call wire.Call) ([]byte, wire.Result) {
	office := countOffice{1, counting.New()}
	restore(previous, &office)
	if r, ok := office.read(c); ok {
		return previous, r
	}
	d := office.execute(c, countStock{gateway{call}})
	return commit(previous, &office, answer(d))
}

func (o *countOffice) execute(c wire.Command, stock counting.Warehouse) decision.Code {
	p, today := o.Program, o.Today
	id, ref, actor := c.ID, c.Ref, c.Actor
	switch c.Op {
	case "advance":
		if c.Day <= today || c.Day > 365000 {
			return "stale"
		}
		o.Today = c.Day
		return decision.OK
	case "policy":
		return p.Define(id, counting.Policy{SKU: c.SKU, Pieces: c.Units, UnitValue: c.Amount, Interval: c.Day, BasisPoints: c.Tax})
	case "register":
		return p.Register(id, ref, c.Site, today)
	case "open":
		return p.Open(id, ref, actor, today, stock)
	case "zone":
		return p.Zone(id, ref, c.Key)
	case "observe":
		return p.ReadBin(id, "empty", actor, c.Units)
	case "check":
		return p.ReadBin(id, "blind", actor, c.Units)
	case "resolve":
		return p.ReadBin(id, "contested", actor, c.Units)
	case "submit":
		return p.Submit(id, actor)
	case "investigate":
		return p.Sheets[id].Investigate(actor, c.Kind)
	case "approve":
		return p.Sheets[id].Approve(actor)
	case "post":
		return p.Post(id, today, stock)
	case "abandon":
		return p.Abandon(id, actor)
	case "seal":
		return p.Seal(id, c.Site, today)
	}
	return decision.Unknown
}
