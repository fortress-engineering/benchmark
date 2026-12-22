package domain

type Worker struct {
	Lane      string
	Kind      WorkAction
	Through   int
	Suspended bool
}

type WorkChoice struct {
	Job          string
	Score, Ready int
}

func (c WorkChoice) betterThan(other WorkChoice) bool {
	if c.Score != other.Score {
		return c.Score > other.Score
	}
	if c.Ready != other.Ready {
		return c.Ready < other.Ready
	}
	return c.Job < other.Job
}

// Preview and claim share the same election. A lease still occupies its
// slot after the end date until a command explicitly relinquishes it.
func (w Worker) Choose(workerID string, today int, lane WorkLane, runs map[string]*Workflow, jobs WorkItems) (WorkChoice, Fault) {
	var best WorkChoice
	if w.Suspended || today > w.Through {
		return best, Forbidden
	}
	if lane.Paused {
		return best, "paused"
	}
	occupied := 0
	for id, j := range jobs {
		run := runs[j.Run]
		if run.Lane != w.Lane {
			continue
		}
		if j.Status == "leased" {
			if j.LastWorker == workerID {
				return WorkChoice{}, "busy"
			}
			occupied++
			continue
		}
		if j.Status != "waiting" || run.Status != "active" || j.Ready > today || (w.Kind != "all" && w.Kind != j.Kind) {
			continue
		}
		if run.Graph.Blocking(id, jobs) > 0 {
			continue
		}
		c := WorkChoice{id, j.Priority + (today-j.Ready)/3, j.Ready}
		if c.betterThan(best) {
			best = c
		}
	}
	if occupied >= lane.Concurrency {
		return WorkChoice{}, "capacity"
	}
	if best.Job == "" {
		return best, "empty"
	}
	return best, ""
}
