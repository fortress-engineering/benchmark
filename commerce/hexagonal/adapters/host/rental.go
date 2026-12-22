package host

import (
	"network/application"
	"network/rental"
	"network/wire"
)

func Rental(store application.Repository[rental.Register], c wire.Command, call wire.Call) wire.Result {
	switch c.Op {
	case "asset", "value", "capital", "wallet", "find", "booking", "calendar", "invoice", "lien", "maintenance", "performance":
		return rentalView(store.Load(), c)
	}
	remote := rentalPeers{call}
	return reply(application.Update(store, func(r *rental.Register) application.Status {
		switch c.Op {
		case "advance":
			return r.Advance(c.Day)
		case "class":
			return r.Class(c.ID, c.SKU, c.Units, c.Amount, c.Day, c.Tax)
		case "acquire":
			return r.Acquire(c.ID, c.Ref, c.Site, c.Actor)
		case "reserve":
			return r.Reserve(c.ID, remote)
		case "commission":
			return r.Commission(c.ID, remote)
		case "retire":
			return r.Retire(c.ID, c.Actor, c.Amount)
		case "snapshot":
			return r.Snapshot(c.ID, c.Site)
		case "rate":
			return r.Rate(c.ID, c.Ref, c.Amount, c.Units, c.Tax)
		case "renter":
			return r.Enroll(c.ID, c.Ref, c.Amount, c.Day, remote)
		case "insure":
			return r.Insure(c.ID, c.Day)
		case "deposit":
			return r.Deposit(c.ID, c.Ref, c.Amount)
		case "withdraw":
			return r.Withdraw(c.ID, c.Ref, c.Amount)
		case "book":
			return r.Book(c.ID, c.Ref, c.Key, c.Actor, c.Day, c.Units)
		case "extend":
			return r.Extend(c.ID, c.Units)
		case "cancel":
			return r.Cancel(c.ID, c.Actor)
		case "pickup":
			return r.Pickup(c.ID, c.Actor, remote)
		case "return":
			return r.Return(c.ID, c.Actor, c.Units)
		case "assess":
			return r.Assess(c.ID, c.Actor, c.Kind, c.Amount)
		case "pay":
			return r.Pay(c.ID, c.Ref, c.Actor, c.Amount)
		case "settle":
			return r.Settle(c.ID, remote)
		case "inspect":
			return r.Inspect(c.ID, c.Actor, c.Kind)
		case "work":
			return r.Work(c.ID, c.Ref, c.SKU, c.Actor, c.Units, c.Amount)
		case "secure":
			return r.Secure(c.ID, remote)
		case "install":
			return r.Install(c.ID, c.Actor, remote)
		case "certify":
			return r.Certify(c.ID, c.Actor, c.Kind)
		default:
			return application.Unknown
		}
	}))
}
