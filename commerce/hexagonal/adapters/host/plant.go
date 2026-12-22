package host

import (
	"network/application"
	"network/plant"
	"network/wire"
)

func Plant(store application.Repository[plant.Factory], c wire.Command, call wire.Call) wire.Result {
	switch c.Op {
	case "standard", "revision", "load", "sheet", "need", "input", "disruption", "quality", "trace", "sources", "variance", "entry", "report":
		return plantView(store.Load(), c)
	}
	stock := plantStock{call: call}
	return reply(application.Update(store, func(f *plant.Factory) application.Status {
		switch c.Op {
		case "advance":
			return f.Advance(c.Day)
		case "recipe":
			return f.Draft(c.ID, c.SKU, c.Actor, c.Units)
		case "ingredient":
			return f.AddIngredient(c.ID, c.Ref, plant.Ingredient{SKU: c.SKU, Units: c.Units, Price: c.Amount, Shrinkage: c.Tax})
		case "approve":
			return f.Approve(c.ID, c.Actor)
		case "shift":
			return f.Roster(c.ID, c.Site, c.Actor, c.Day, c.Units, c.Amount)
		case "plan":
			return f.Plan(c.ID, c.Ref, c.Key, c.Units, c.Day, c.Actor)
		case "scrapplan":
			return f.ScrapPlan(c.ID, c.Actor)
		case "slip":
			return f.Issue(c.ID, c.Ref, c.Key, c.Units, c.Amount, c.Actor)
		case "secure":
			return f.Secure(c.ID, stock)
		case "consume":
			return f.Consume(c.ID, stock)
		case "start":
			return f.Start(c.ID, c.Actor)
		case "pause":
			return f.Pause(c.ID, c.Actor, c.Kind)
		case "resume":
			return f.Resume(c.ID, c.Actor)
		case "finish":
			return f.Finish(c.ID, c.Actor, c.Units, c.Amount)
		case "sample":
			return f.Sample(c.ID, c.Ref, c.Actor, c.Units, c.Tax)
		case "verdict":
			return f.Verdict(c.ID, c.Actor)
		case "store":
			return f.Store(c.ID, stock)
		case "post":
			return f.Post(c.ID, c.Ref, c.Actor)
		case "books":
			return f.Seal(c.ID, c.Site)
		default:
			return application.Unknown
		}
	}))
}
