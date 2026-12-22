package scheduler

import "network/application"

func (o *Office) Fail(id, actor, kind string) application.Status {
	l, status := o.held(id, actor)
	if status != application.OK {
		return status
	}
	if kind != "permanent" && kind != "transient" {
		return application.Invalid
	}
	o.retire(l, kind)
	return application.OK
}

func (o *Office) Reap(id string) application.Status {
	l := o.Leases[id]
	if l == nil {
		return application.Missing
	}
	if l.Status != "active" {
		return application.Conflict
	}
	if o.Today <= l.End {
		return "early"
	}
	o.retire(l, "expired")
	return application.OK
}

func (o *Office) retire(l *Lease, reason string) {
	j := o.finish(l, reason)
	limit := o.Lanes[o.Runs[j.Run].Lane].Attempts
	if reason == "permanent" || j.Attempts >= limit {
		j.Status = "dead"
		return
	}
	j.Status = "waiting"
	j.Ready = o.Today + min(30, 1<<(j.Attempts-1))
}

func (o *Office) Redrive(id, actor string, day int) application.Status {
	j := o.Jobs[id]
	if j == nil {
		return application.Missing
	}
	r := o.Runs[j.Run]
	if j.Status != "dead" || r.Status != "active" {
		return application.Conflict
	}
	if actor == r.Owner || actor == j.LastWorker {
		return application.Forbidden
	}
	if day < o.Today || day > lastDay {
		return application.Invalid
	}
	j.Status, j.Ready, j.Attempts = "waiting", day, 0
	j.Redrives++
	return application.OK
}
