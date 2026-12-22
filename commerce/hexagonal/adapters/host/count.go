package host

import (
	"network/application"
	"network/count"
	"network/wire"
)

func Count(store application.Repository[count.Office], c wire.Command, call wire.Call) wire.Result {
	switch c.Op {
	case "due", "tally", "exposure", "sheet", "classify", "report":
		return countView(store.Load(), c)
	}
	return reply(application.Update(store, func(o *count.Office) application.Status {
		switch c.Op {
		case "advance":
			return o.Advance(c.Day)
		case "policy":
			return o.Policy(c.ID, count.Policy{SKU: c.SKU, Tolerance: c.Units, Value: c.Amount, Interval: c.Day, BasisPoints: c.Tax})
		case "register":
			return o.Register(c.ID, c.Ref, c.Site)
		case "open":
			return o.Open(c.ID, c.Ref, c.Actor, countWarehouse{call})
		case "zone":
			return o.Zone(c.ID, c.Ref, c.Key)
		case "observe":
			return o.Observe(c.ID, c.Actor, c.Units)
		case "check":
			return o.Check(c.ID, c.Actor, c.Units)
		case "resolve":
			return o.Resolve(c.ID, c.Actor, c.Units)
		case "submit":
			return o.Submit(c.ID, c.Actor)
		case "investigate":
			return o.Investigate(c.ID, c.Actor, c.Kind)
		case "approve":
			return o.Approve(c.ID, c.Actor)
		case "post":
			return o.Post(c.ID, countWarehouse{call})
		case "abandon":
			return o.Abandon(c.ID, c.Actor)
		case "seal":
			return o.Seal(c.ID, c.Site)
		default:
			return application.Unknown
		}
	}))
}
