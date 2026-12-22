package host

import (
	"network/application"
	"network/merchant"
	"network/wire"
)

func Merchant(store application.Repository[merchant.Register], c wire.Command, call wire.Call) wire.Result {
	switch c.Op {
	case "entitlement", "return", "balance", "payment", "line", "amendment", "book", "shipment":
		return project(store.Load(), c)
	}
	remote := peers{call: call}
	return reply(application.Update(store, func(m *merchant.Register) application.Status {
		switch c.Op {
		case "order":
			return m.Import(c.ID, c.SKU, c.Units, c.Amount, c.Tax)
		case "request":
			return m.Allocate(c.ID, merchant.Request{Ref: c.Ref, Site: c.Site, Requester: c.Actor, Units: c.Units})
		case "collect":
			return m.Collect(c.ID, remote)
		case "confirm":
			return m.Confirm(c.ID, c.Actor, remote)
		case "label":
			return m.Label(c.ID, c.Ref, c.Actor)
		case "tender":
			return m.Tender(c.ID, remote)
		case "track":
			return m.Track(c.ID, remote)
		case "fund":
			return m.Fund(c.ID, c.Amount)
		case "payout":
			return m.Payout(c.ID, c.Amount, c.Actor)
		case "refund":
			return m.Refund(c.ID, c.Ref, c.Actor)
		case "void":
			return m.Void(c.ID, c.Actor)
		case "authorize":
			return m.Authorize(c.ID, c.Actor)
		case "send":
			return m.Send(c.ID, remote)
		case "reconcile":
			return m.Reconcile(c.ID, remote)
		case "reverse":
			return m.Reverse(c.ID, c.Actor)
		case "statement":
			return m.Upload(c.ID, c.Ref, c.Amount, c.Actor)
		case "match":
			return m.Match(c.ID, c.Actor)
		case "correct":
			return m.Correct(c.ID, c.Amount, c.Actor)
		case "close":
			return m.Close(c.Day)
		case "amend":
			return m.Amend(c.ID, c.Ref, c.Day, c.Amount, c.Actor)
		default:
			return application.Unknown
		}
	}))
}
