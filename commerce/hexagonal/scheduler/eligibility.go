package scheduler

import "network/application"

type Worker struct {
	Lane, Kind string
	Through    int
	Suspended  bool
}

func (o *Office) Register(id, lane, kind string, through int) application.Status {
	if o.Workers[id] != nil {
		return application.Duplicate
	}
	if o.Lanes[lane] == nil {
		return application.Missing
	}
	if (kind != "all" && !retryable(kind)) || through < o.Today || through > lastDay {
		return application.Invalid
	}
	o.Workers[id] = &Worker{Lane: lane, Kind: kind, Through: through}
	return application.OK
}

func (o *Office) Suspend(id string, suspended bool) application.Status {
	w := o.Workers[id]
	if w == nil {
		return application.Missing
	}
	if w.Suspended == suspended {
		return application.Conflict
	}
	w.Suspended = suspended
	return application.OK
}

type Offer struct {
	Job          string
	Score, Ready int
}

func (a Offer) precedes(b Offer) bool {
	if a.Score != b.Score {
		return a.Score > b.Score
	}
	if a.Ready != b.Ready {
		return a.Ready < b.Ready
	}
	return a.Job < b.Job
}

// A lease occupies both slots until explicitly ended, even after expiry.
func (o *Office) availability(id string) application.Status {
	w := o.Workers[id]
	if w == nil {
		return application.Missing
	}
	if w.Suspended || o.Today > w.Through {
		return application.Forbidden
	}
	lane := o.Lanes[w.Lane]
	if lane.Paused {
		return "paused"
	}
	occupied := 0
	for _, l := range o.Leases {
		if l.Status != "active" {
			continue
		}
		if l.Worker == id {
			return "busy"
		}
		if o.Workers[l.Worker].Lane == w.Lane {
			occupied++
		}
	}
	if occupied >= lane.Concurrency {
		return "capacity"
	}
	return application.OK
}

func (o *Office) Next(id string) (Offer, application.Status) {
	var best Offer
	if s := o.availability(id); s != application.OK {
		return best, s
	}
	w := o.Workers[id]
	for key, j := range o.Jobs {
		if j.Status != "waiting" || j.Ready > o.Today || (w.Kind != "all" && w.Kind != j.Kind) {
			continue
		}
		r := o.Runs[j.Run]
		if r.Status != "active" || r.Lane != w.Lane || o.blocking(j) > 0 {
			continue
		}
		candidate := Offer{key, j.Priority + (o.Today-j.Ready)/3, j.Ready}
		if candidate.precedes(best) {
			best = candidate
		}
	}
	if best.Job == "" {
		return best, "empty"
	}
	return best, application.OK
}
