package scheduler

import "network/application"

type Run struct {
	Lane, Owner, Status string
	Jobs                []string
}

type Job struct {
	Run, Kind, Key, Status              string
	Priority, Ready, Attempts, Redrives int
	CurrentLease, LastWorker            string
	Requires                            map[string]bool
}

func (o *Office) Draft(id, lane, owner string) application.Status {
	if o.Runs[id] != nil {
		return application.Duplicate
	}
	if o.Lanes[lane] == nil {
		return application.Missing
	}
	o.Runs[id] = &Run{Lane: lane, Owner: owner, Status: "draft"}
	return application.OK
}

func (o *Office) Task(id, run, kind, key string, priority, ready int) application.Status {
	if o.Jobs[id] != nil {
		return application.Duplicate
	}
	r := o.Runs[run]
	if r == nil {
		return application.Missing
	}
	if r.Status != "draft" {
		return application.Conflict
	}
	if !retryable(kind) || priority < 1 || priority > 100 || ready < o.Today || ready > lastDay {
		return application.Invalid
	}
	for _, other := range r.Jobs {
		j := o.Jobs[other]
		if j.Kind == kind && j.Key == key {
			return application.Duplicate
		}
	}
	if len(r.Jobs) >= o.Lanes[r.Lane].Capacity {
		return "limit"
	}
	o.Jobs[id] = &Job{Run: run, Kind: kind, Key: key, Status: "waiting", Priority: priority, Ready: ready, Requires: make(map[string]bool)}
	r.Jobs = append(r.Jobs, id)
	return application.OK
}

func (o *Office) Publish(id, owner string) application.Status {
	r := o.Runs[id]
	if r == nil {
		return application.Missing
	}
	if r.Status != "draft" {
		return application.Conflict
	}
	if owner != r.Owner {
		return application.Forbidden
	}
	if len(r.Jobs) == 0 {
		return "empty"
	}
	r.Status = "active"
	return application.OK
}

func (o *Office) Cancel(id, owner string) application.Status {
	r := o.Runs[id]
	if r == nil {
		return application.Missing
	}
	if r.Status != "draft" && r.Status != "active" {
		return application.Conflict
	}
	if owner != r.Owner {
		return application.Forbidden
	}
	if o.Progress(r)["leased"] != 0 {
		return "busy"
	}
	for _, key := range r.Jobs {
		if j := o.Jobs[key]; j.Status != "succeeded" {
			j.Status = "cancelled"
		}
	}
	r.Status = "cancelled"
	return application.OK
}

func (o *Office) Progress(r *Run) map[string]int {
	counts := make(map[string]int)
	for _, key := range r.Jobs {
		counts[o.Jobs[key].Status]++
	}
	return counts
}
