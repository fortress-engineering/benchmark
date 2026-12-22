// Package scheduler manages work grants and durable execution records.
package scheduler

import "network/application"

const lastDay = 365000

type Office struct {
	Today      int
	Lanes      map[string]*Lane
	Runs       map[string]*Run
	Jobs       map[string]*Job
	Workers    map[string]*Worker
	Leases     map[string]*Lease
	Statements map[string]Statement
}

func New() *Office {
	return &Office{Today: 1, Lanes: make(map[string]*Lane), Runs: make(map[string]*Run),
		Jobs: make(map[string]*Job), Workers: make(map[string]*Worker),
		Leases: make(map[string]*Lease), Statements: make(map[string]Statement)}
}

func (o *Office) Advance(day int) application.Status {
	if day <= o.Today || day > lastDay {
		return "stale"
	}
	o.Today = day
	return application.OK
}

type Lane struct {
	Concurrency, Duration, Attempts, Capacity int
	Paused                                    bool
}

func (o *Office) AddLane(id string, concurrency, duration, attempts, capacity int) application.Status {
	if o.Lanes[id] != nil {
		return application.Duplicate
	}
	if concurrency < 1 || concurrency > 100 || duration < 1 || duration > 30 ||
		attempts < 1 || attempts > 12 || capacity < 1 || capacity > 1000 {
		return application.Invalid
	}
	o.Lanes[id] = &Lane{Concurrency: concurrency, Duration: duration, Attempts: attempts, Capacity: capacity}
	return application.OK
}

func (o *Office) Pause(id string, paused bool) application.Status {
	l := o.Lanes[id]
	if l == nil {
		return application.Missing
	}
	if l.Paused == paused {
		return application.Conflict
	}
	l.Paused = paused
	return application.OK
}
