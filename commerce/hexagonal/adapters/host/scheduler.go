package host

import (
	"network/application"
	"network/scheduler"
	"network/wire"
)

func Scheduler(store application.Repository[scheduler.Office], c wire.Command, call wire.Call) wire.Result {
	switch c.Op {
	case "progress", "plan", "impact", "job", "next", "lease", "history":
		return schedulerView(store.Load(), c)
	}
	return reply(application.Update(store, func(o *scheduler.Office) application.Status {
		switch c.Op {
		case "advance":
			return o.Advance(c.Day)
		case "lane":
			return o.AddLane(c.ID, c.Units, c.Day, c.Amount, c.Tax)
		case "pause", "resume":
			return o.Pause(c.ID, c.Op == "pause")
		case "run":
			return o.Draft(c.ID, c.Ref, c.Actor)
		case "task":
			return o.Task(c.ID, c.Ref, c.Kind, c.Key, c.Amount, c.Day)
		case "depend", "detach":
			return o.Dependency(c.ID, c.Ref, c.Op == "detach")
		case "publish":
			return o.Publish(c.ID, c.Actor)
		case "cancel":
			return o.Cancel(c.ID, c.Actor)
		case "register":
			return o.Register(c.ID, c.Ref, c.Kind, c.Day)
		case "suspend", "reinstate":
			return o.Suspend(c.ID, c.Op == "suspend")
		case "claim":
			return o.Claim(c.ID, c.Ref, c.Actor)
		case "renew":
			return o.Renew(c.ID, c.Actor)
		case "deliver":
			return o.Deliver(c.ID, c.Actor, executionAdapter{call})
		case "fail":
			return o.Fail(c.ID, c.Actor, c.Kind)
		case "reap":
			return o.Reap(c.ID)
		case "redrive":
			return o.Redrive(c.ID, c.Actor, c.Day)
		case "snapshot":
			return o.Snapshot(c.ID, c.Ref)
		default:
			return application.Unknown
		}
	}))
}
