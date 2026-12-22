package host

import (
	"network/application"
	"network/supply"
	"network/wire"
)

func Supply(store application.Repository[supply.Office], c wire.Command, call wire.Call) wire.Result {
	switch c.Op {
	case "partner", "agreement", "forecast", "rank", "tender", "purchase", "inbound", "window", "quality", "bill", "aging":
		return supplyView(store.Load(), c.Op, c.ID)
	}
	remote := peers{call: call}
	return reply(application.Update(store, func(o *supply.Office) application.Status {
		switch c.Op {
		case "supplier":
			return o.Supplier(c.ID, c.Amount, c.Day, c.Kind)
		case "suspend":
			return o.Suspend(c.ID)
		case "reinstate":
			return o.Reinstate(c.ID)
		case "revise":
			return o.Revise(c.ID, c.Amount, c.Day)
		case "advance":
			return o.Advance(c.Day)
		case "terms":
			return o.Terms(c.ID, supply.Agreement{Supplier: c.Ref, SKU: c.SKU, Price: c.Amount, Lot: c.Units, Rate: c.Tax, Expiry: c.Day})
		case "rescind":
			return o.Rescind(c.ID)
		case "plan":
			return o.Plan(c.ID, c.Site, c.SKU, c.Units, c.Amount)
		case "survey":
			return o.Survey(c.ID, remote)
		case "solicit":
			return o.Solicit(c.ID, c.Ref, c.Units, c.Day, c.Actor)
		case "bid":
			return o.Bid(c.ID, c.Ref, c.Key, c.Amount, c.Day)
		case "award":
			return o.Award(c.ID, c.Ref, c.Actor)
		case "withdraw":
			return o.Withdraw(c.ID, c.Actor)
		case "terminate":
			return o.Terminate(c.ID, c.Actor)
		case "slot":
			return o.Slot(c.ID, c.Site, c.Day, c.Units)
		case "book":
			return o.Book(c.ID, c.Ref, c.Key, c.Units)
		case "arrive":
			return o.Arrive(c.ID, c.Actor)
		case "accept":
			return o.Accept(c.ID, c.Actor)
		case "putaway":
			return o.Putaway(c.ID, remote)
		case "invoice":
			return o.Invoice(c.ID, c.Ref, supply.Amounts{Gross: c.Amount, Tax: c.Tax}, c.Actor)
		case "resolve":
			return o.Resolve(c.ID, supply.Amounts{Gross: c.Amount, Tax: c.Tax}, c.Actor)
		case "approve":
			return o.Approve(c.ID, c.Actor)
		case "remit":
			return o.Remit(c.ID, remote)
		case "clear":
			return o.Clear(c.ID, remote)
		default:
			return application.Unknown
		}
	}))
}
