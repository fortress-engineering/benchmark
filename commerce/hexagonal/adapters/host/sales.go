package host

import (
	"network/application"
	"network/sales"
	"network/wire"
)

func Sales(store application.Repository[sales.Office], c wire.Command, call wire.Call) wire.Result {
	switch c.Op {
	case "account", "quota", "pool", "offer", "progress", "receivable", "receipt", "allocation", "age", "collection", "history":
		return salesView(store.Load(), c.Op, c.ID, c.Version)
	}
	remote := salesPeers{call: call}
	return reply(application.Update(store, func(o *sales.Office) application.Status {
		switch c.Op {
		case "customer":
			return o.Customer(c.ID, c.Kind, c.Amount, c.Day)
		case "block":
			return o.Block(c.ID)
		case "release":
			return o.Release(c.ID)
		case "limit":
			return o.Limit(c.ID, c.Amount)
		case "clock":
			return o.Advance(c.Day)
		case "rate":
			return o.Rate(c.ID, c.Kind, c.Amount)
		case "tariff":
			return o.Tariff(c.ID, sales.Tariff{SKU: c.SKU, Currency: c.Kind, Price: c.Amount, Minimum: c.Units, Expiry: c.Day})
		case "retire":
			return o.Retire(c.ID)
		case "deal":
			return o.Deal(c.ID, sales.Deal{Buyer: c.Ref, SKU: c.SKU, Price: c.Amount, Units: c.Units, Expiry: c.Day})
		case "promotion":
			return o.Promotion(c.ID, sales.Promotion{SKU: c.SKU, Currency: c.Kind, Allowance: c.Amount, Rate: c.Tax, Expiry: c.Day})
		case "quote":
			return o.Quote(c.ID, sales.Request{Buyer: c.Ref, SKU: c.SKU, Site: c.Site, Units: c.Units, TaxRate: c.Tax, Expiry: c.Day, Promo: c.Key})
		case "abandon":
			return o.Abandon(c.ID)
		case "sale":
			return o.Confirm(c.ID, c.Ref, c.Actor)
		case "allocate":
			return o.Allocate(c.ID, remote)
		case "recall":
			return o.Recall(c.ID, c.Actor)
		case "cancel":
			return o.Cancel(c.ID, remote)
		case "pick":
			return o.Pick(c.ID, c.Actor)
		case "ship":
			return o.Ship(c.ID, remote)
		case "route":
			return o.Route(c.ID, remote)
		case "prove":
			return o.Prove(c.ID, remote)
		case "export":
			return o.Export(c.ID, remote)
		case "bill":
			return o.Bill(c.ID, c.Ref, c.Actor)
		case "deposit":
			return o.Deposit(c.ID, c.Ref, c.Amount, c.Actor)
		case "apply":
			return o.Apply(c.ID, c.Ref, c.Key, c.Units, c.Actor)
		case "chase":
			return o.Chase(c.ID, c.Ref, c.Day, c.Actor)
		case "review":
			return o.Review(c.ID)
		case "statement":
			return o.Statement(c.ID, c.Ref)
		default:
			return application.Unknown
		}
	}))
}
