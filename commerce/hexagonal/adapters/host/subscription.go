package host

import (
	"network/application"
	"network/subscription"
	"network/wire"
)

func Subscription(store application.Repository[subscription.Register], c wire.Command, call wire.Call) wire.Result {
	switch c.Op {
	case "price", "contract", "reading", "estimate", "invoice", "wallet", "decision", "earned", "report":
		return subscriptionView(store.Load(), c)
	}
	remote := subscriptionPeers{call: call}
	return reply(application.Update(store, func(r *subscription.Register) application.Status {
		switch c.Op {
		case "advance":
			return r.Advance(c.Day)
		case "plan":
			return r.Plan(c.ID, c.SKU, c.Day, c.Amount, c.Units, c.Tax)
		case "band":
			return r.Band(c.ID, c.Ref, c.Units, c.Amount)
		case "seal":
			return r.Seal(c.ID)
		case "withdraw":
			return r.Withdraw(c.ID)
		case "apply":
			return r.Apply(c.ID, c.Ref, c.Key, c.Actor, remote)
		case "activate":
			return r.Activate(c.ID, remote)
		case "cancel":
			return r.Cancel(c.ID, c.Actor)
		case "change":
			return r.Change(c.ID, c.Ref, c.Actor)
		case "stop":
			return r.Stop(c.ID, c.Actor)
		case "event":
			return r.Event(c.ID, c.Ref, c.Day, c.Units)
		case "adjust":
			return r.Adjust(c.ID, c.Ref, c.Actor, c.Units)
		case "bill":
			return r.Bill(c.ID, c.Ref)
		case "renew":
			return r.Renew(c.ID, remote)
		case "terminate":
			return r.Terminate(c.ID)
		case "deposit":
			return r.Deposit(c.ID, c.Actor, c.Amount)
		case "pay":
			return r.Pay(c.ID, c.Ref, c.Key, c.Amount)
		case "dispute":
			return r.Dispute(c.ID, c.Ref, c.Actor, c.Amount)
		case "resolve":
			return r.Resolve(c.ID, c.Actor, c.Amount)
		case "export":
			return r.Export(c.ID, remote)
		case "sealbook":
			return r.SealBook(c.ID, c.Actor)
		default:
			return application.Unknown
		}
	}))
}
