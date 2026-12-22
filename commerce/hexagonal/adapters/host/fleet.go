package host

import (
	"network/application"
	"network/fleet"
	"network/wire"
)

func Fleet(store application.Repository[fleet.Fleet], c wire.Command, call wire.Call) wire.Result {
	switch c.Op {
	case "path", "schedule", "trip", "climate", "handling", "cargo", "cost", "economics", "statement":
		return fleetView(store.Load(), c)
	}
	stock := fleetWarehouse{call}
	return reply(application.Update(store, func(f *fleet.Fleet) application.Status {
		switch c.Op {
		case "advance":
			return f.Advance(c.Day)
		case "terminal":
			return f.AddTerminal(c.ID, c.Kind, c.Units)
		case "lane":
			return f.AddLane(c.ID, c.Site, c.Ref, c.Day, c.Amount, c.Tax)
		case "embargo", "reopen":
			return f.SetEmbargo(c.ID, c.Op == "embargo")
		case "vehicle":
			return f.Vehicle(c.ID, c.Kind, c.Units, c.Amount)
		case "ground", "restore":
			return f.Ground(c.ID, c.Op == "ground")
		case "license":
			return f.License(c.ID, c.Kind, c.Day, c.Units)
		case "run":
			return f.Plan(c.ID, c.Ref, c.Key, c.Actor, c.Day)
		case "withdraw":
			return f.Withdraw(c.ID)
		case "freight":
			return f.Book(c.ID, c.Ref, c.SKU, c.Kind, c.Units, c.Amount, c.Tax, c.Day)
		case "cancel":
			return f.Cancel(c.ID)
		case "commit":
			return f.Commit(c.ID)
		case "reserve":
			return f.Reserve(c.ID, stock)
		case "load":
			return f.Load(c.ID, stock)
		case "depart":
			return f.Depart(c.ID, c.Actor)
		case "reading":
			return f.Record(c.ID, c.Ref, c.Day, c.Amount)
		case "arrive":
			return f.Arrive(c.ID, c.Actor)
		case "unload":
			return f.Unload(c.ID, c.Actor, c.Units)
		case "test":
			return f.Test(c.ID, c.Actor, c.Kind)
		case "receive":
			return f.Receive(c.ID, stock)
		case "finish":
			return f.Finish(c.ID)
		case "claim":
			return f.File(c.ID, c.Ref, c.Actor, c.Amount)
		case "settle":
			return f.Settle(c.ID, c.Actor, c.Amount)
		case "seal":
			return f.Seal(c.ID, c.Ref)
		default:
			return application.Unknown
		}
	}))
}
