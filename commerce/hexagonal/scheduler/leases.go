package scheduler

import "network/application"

type Lease struct {
	Job, Worker, Status           string
	Start, End, Renewed, Finished int
}

func (o *Office) Claim(id, job, actor string) application.Status {
	if o.Leases[id] != nil {
		return application.Duplicate
	}
	j := o.Jobs[job]
	if j == nil {
		return application.Missing
	}
	best, status := o.Next(actor)
	if status != application.OK {
		return status
	}
	if best.Job != job {
		return "priority"
	}
	w := o.Workers[actor]
	end := min(o.Today+o.Lanes[w.Lane].Duration-1, w.Through)
	o.Leases[id] = &Lease{Job: job, Worker: actor, Status: "active", Start: o.Today, End: end}
	j.Status, j.CurrentLease, j.LastWorker = "leased", id, actor
	j.Attempts++
	return application.OK
}

// Worker actions are fenced by the specific lease, never just by job ID.
func (o *Office) held(id, actor string) (*Lease, application.Status) {
	l := o.Leases[id]
	if l == nil {
		return nil, application.Missing
	}
	if l.Status != "active" {
		return nil, application.Conflict
	}
	if l.Worker != actor {
		return nil, application.Forbidden
	}
	if o.Today > l.End {
		return nil, "expired"
	}
	if o.Workers[actor].Suspended {
		return nil, application.Forbidden
	}
	return l, application.OK
}

func (o *Office) Renew(id, actor string) application.Status {
	l, status := o.held(id, actor)
	if status != application.OK {
		return status
	}
	if l.Renewed != 0 {
		return "limit"
	}
	w := o.Workers[actor]
	end := min(l.End+o.Lanes[w.Lane].Duration, w.Through)
	if end == l.End {
		return "horizon"
	}
	l.End, l.Renewed = end, 1
	return application.OK
}

func (o *Office) finish(l *Lease, status string) *Job {
	l.Status, l.Finished = status, o.Today
	j := o.Jobs[l.Job]
	j.CurrentLease = ""
	return j
}
