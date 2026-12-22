// Package dispatch arbitrates work grants across workflows. Lease history
// is authoritative for both lane occupancy and individual worker holds.
package dispatch

import (
	"network/decision"
	"network/workflow"
)

type Board struct {
	Lanes      map[string]*Lane
	Workers    map[string]*Worker
	Leases     map[string]*Lease
	Statements map[string]Statement
}

func New() Board {
	return Board{Lanes: map[string]*Lane{}, Workers: map[string]*Worker{}, Leases: map[string]*Lease{}, Statements: map[string]Statement{}}
}

type Lane struct {
	Concurrency, Duration, Attempts, Capacity int
	Paused                                    bool
}

func (b Board) Create(id string, l Lane) decision.Code {
	if b.Lanes[id] != nil {
		return decision.Duplicate
	}
	if l.Concurrency < 1 || l.Concurrency > 100 || l.Duration < 1 || l.Duration > 30 || l.Attempts < 1 || l.Attempts > 12 || l.Capacity < 1 || l.Capacity > 1000 {
		return decision.Invalid
	}
	b.Lanes[id] = &l
	return decision.OK
}

func (l *Lane) Pause(paused bool) decision.Code {
	if l == nil {
		return decision.Missing
	}
	if l.Paused == paused {
		return decision.Conflict
	}
	l.Paused = paused
	return decision.OK
}

type Worker struct {
	Lane, Kind string
	Through    int
	Suspended  bool
}

func (b Board) Register(id, lane, kind string, through, today int) decision.Code {
	if b.Workers[id] != nil {
		return decision.Duplicate
	}
	if b.Lanes[lane] == nil {
		return decision.Missing
	}
	if (kind != "all" && !workflow.Retryable(kind)) || through < today || through > 365000 {
		return decision.Invalid
	}
	b.Workers[id] = &Worker{Lane: lane, Kind: kind, Through: through}
	return decision.OK
}

func (w *Worker) Suspend(suspended bool) decision.Code {
	if w == nil {
		return decision.Missing
	}
	if w.Suspended == suspended {
		return decision.Conflict
	}
	w.Suspended = suspended
	return decision.OK
}
