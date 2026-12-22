// Package workflow owns the structure and lifetime of a run, including
// every job in its dependency graph. The catalog indexes globally unique
// job IDs without sharing mutable job copies across snapshots.
package workflow

import "network/decision"

type Catalog struct {
	Runs   map[string]*Run
	JobRun map[string]string
}

func New() Catalog {
	return Catalog{Runs: map[string]*Run{}, JobRun: map[string]string{}}
}

type Run struct {
	Lane, Owner, Status string
	Jobs                map[string]*Job
}

func (c Catalog) Draft(id, lane, owner string, laneExists bool) decision.Code {
	if c.Runs[id] != nil {
		return decision.Duplicate
	}
	if !laneExists {
		return decision.Missing
	}
	c.Runs[id] = &Run{Lane: lane, Owner: owner, Status: "draft", Jobs: map[string]*Job{}}
	return decision.OK
}

func (c Catalog) Lookup(id string) (*Run, *Job) {
	r := c.Runs[c.JobRun[id]]
	if r == nil {
		return nil, nil
	}
	return r, r.Jobs[id]
}

type Action struct{ Kind, Key string }

func Retryable(kind string) bool {
	switch kind {
	case "payment", "dock", "label", "payVendor", "restock", "sale", "repair", "produce", "freight", "receipt", "relief", "hire":
		return true
	}
	return false
}

type Job struct {
	Action
	Priority, Ready           int
	Requires                  map[string]bool
	Status, Lease, LastWorker string
	Attempts, Redrives        int
}

func (c Catalog) Add(id, run string, action Action, priority, ready, today, limit int) decision.Code {
	if _, ok := c.JobRun[id]; ok {
		return decision.Duplicate
	}
	r := c.Runs[run]
	if r == nil {
		return decision.Missing
	}
	if r.Status != "draft" {
		return decision.Conflict
	}
	if !Retryable(action.Kind) || priority < 1 || priority > 100 || ready < today || ready > 365000 {
		return decision.Invalid
	}
	for _, j := range r.Jobs {
		if j.Action == action {
			return decision.Duplicate
		}
	}
	if len(r.Jobs) >= limit {
		return "limit"
	}
	r.Jobs[id] = &Job{Action: action, Priority: priority, Ready: ready, Requires: map[string]bool{}, Status: "waiting"}
	c.JobRun[id] = run
	return decision.OK
}

func (r *Run) Publish(actor string) decision.Code {
	if r == nil {
		return decision.Missing
	}
	if r.Status != "draft" {
		return decision.Conflict
	}
	if r.Owner != actor {
		return decision.Forbidden
	}
	if len(r.Jobs) == 0 {
		return "empty"
	}
	r.Status = "active"
	return decision.OK
}

func (r *Run) Cancel(actor string) decision.Code {
	if r == nil {
		return decision.Missing
	}
	if r.Status != "draft" && r.Status != "active" {
		return decision.Conflict
	}
	if r.Owner != actor {
		return decision.Forbidden
	}
	if r.Progress().Leased > 0 {
		return "busy"
	}
	for _, j := range r.Jobs {
		if j.Status != "succeeded" {
			j.Status = "cancelled"
		}
	}
	r.Status = "cancelled"
	return decision.OK
}

type Progress struct{ Waiting, Leased, Dead, Succeeded, Cancelled int }

func (r *Run) Progress() Progress {
	var p Progress
	for _, j := range r.Jobs {
		switch j.Status {
		case "waiting":
			p.Waiting++
		case "leased":
			p.Leased++
		case "dead":
			p.Dead++
		case "succeeded":
			p.Succeeded++
		case "cancelled":
			p.Cancelled++
		}
	}
	return p
}
