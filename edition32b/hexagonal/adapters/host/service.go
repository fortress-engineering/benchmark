package host

import (
	"network/application"
	"network/depot"
	"network/wire"
)

func Service(store application.Repository[depot.Depot], c wire.Command, call wire.Call) wire.Result {
	switch c.Op {
	case "device", "bulletin", "estimate", "case", "capacity", "component", "invoice", "claim", "report":
		return serviceView(store.Load(), c)
	}
	remote := servicePeers{call: call}
	return reply(application.Update(store, func(d *depot.Depot) application.Status {
		switch c.Op {
		case "advance":
			return d.Advance(c.Day)
		case "policy":
			return d.Policy(c.ID, c.SKU, c.Amount, c.Units, c.Day, c.Tax)
		case "retire":
			return d.Retire(c.ID)
		case "enroll":
			return d.Enroll(c.ID, c.Ref, c.Key, c.Actor, remote)
		case "transfer":
			return d.Transfer(c.ID, c.Ref, c.Actor)
		case "retiredevice":
			return d.RetireDevice(c.ID, c.Actor)
		case "recall":
			return d.Recall(c.ID, c.SKU, c.Site, c.Day)
		case "lift":
			return d.Lift(c.ID)
		case "ticket":
			return d.Ticket(c.ID, c.Ref, c.Site, c.Actor, c.Key, remote)
		case "diagnose":
			return d.Diagnose(c.ID, c.Kind, c.Actor, c.Amount)
		case "part":
			return d.Part(c.ID, c.Ref, c.SKU, c.Units, c.Amount)
		case "remove":
			return d.Remove(c.ID)
		case "consent":
			return d.Consent(c.ID, c.Actor, c.Amount)
		case "cancel":
			return d.Cancel(c.ID, c.Actor)
		case "bench":
			return d.Bench(c.ID, c.Site, c.Day, c.Units, c.Actor)
		case "schedule":
			return d.Schedule(c.ID, c.Ref)
		case "reschedule":
			return d.Reschedule(c.ID, c.Ref)
		case "reserve":
			return d.Reserve(c.ID, remote)
		case "install":
			return d.Install(c.ID, c.Actor, remote)
		case "complete":
			return d.Complete(c.ID, c.Actor)
		case "payment":
			return d.Payment(c.ID, c.Ref, c.Amount, c.Actor)
		case "release":
			return d.Release(c.ID, remote)
		case "close":
			return d.Close(c.ID, remote)
		case "file":
			return d.File(c.ID, c.Ref, c.Actor)
		case "assess":
			return d.Assess(c.ID, c.Actor, c.Amount)
		case "appeal":
			return d.Appeal(c.ID, c.Actor)
		case "decide":
			return d.Decide(c.ID, c.Actor, c.Amount)
		case "accept":
			return d.Accept(c.ID, c.Actor)
		case "snapshot":
			return d.Snapshot(c.ID, c.Site)
		default:
			return application.Unknown
		}
	}))
}
