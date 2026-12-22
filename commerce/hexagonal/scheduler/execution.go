package scheduler

import "network/application"

// Executor must preserve the action's key across attempts and redrives.
// A peer may already have committed the effect of an earlier delivery.
type Executor interface {
	Execute(kind, key string) application.Status
}

func retryable(kind string) bool {
	switch kind {
	case "payment", "dock", "label", "payVendor", "restock", "sale", "repair", "produce", "freight", "receipt", "relief", "hire":
		return true
	}
	return false
}

func (o *Office) Deliver(id, actor string, executor Executor) application.Status {
	if l := o.Leases[id]; l != nil && l.Status == "done" && l.Worker == actor {
		return application.OK
	}
	l, status := o.held(id, actor)
	if status != application.OK {
		return status
	}
	j := o.Jobs[l.Job]
	if s := executor.Execute(j.Kind, j.Key); s != application.OK {
		return s
	}
	o.finish(l, "done")
	j.Status = "succeeded"
	r := o.Runs[j.Run]
	if o.Progress(r)["succeeded"] == len(r.Jobs) {
		r.Status = "complete"
	}
	return application.OK
}
