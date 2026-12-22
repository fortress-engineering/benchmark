package workflow

import "network/decision"

// Attempts belong to the job, independent of which worker wins a retry.
// The dispatcher holds the unique lease until it records an outcome.
func (j *Job) Start(lease, worker string) {
	j.Status, j.Lease, j.LastWorker = "leased", lease, worker
	j.Attempts++
}

func (r *Run) Succeed(id string) {
	j := r.Jobs[id]
	j.Status, j.Lease = "succeeded", ""
	if r.Progress().Succeeded == len(r.Jobs) {
		r.Status = "complete"
	}
}

func (j *Job) Fail(today, cap int, permanent bool) {
	j.Lease = ""
	if permanent || j.Attempts >= cap {
		j.Status = "dead"
		return
	}
	j.Status = "waiting"
	j.Ready = today + min(30, 1<<(j.Attempts-1))
}

func (c Catalog) Redrive(id, actor string, ready, today int) decision.Code {
	r, j := c.Lookup(id)
	if j == nil {
		return decision.Missing
	}
	if r.Status != "active" || j.Status != "dead" {
		return decision.Conflict
	}
	if actor == r.Owner || actor == j.LastWorker {
		return decision.Forbidden
	}
	if ready < today || ready > 365000 {
		return decision.Invalid
	}
	j.Status, j.Ready, j.Attempts = "waiting", ready, 0
	j.Redrives++
	return decision.OK
}
