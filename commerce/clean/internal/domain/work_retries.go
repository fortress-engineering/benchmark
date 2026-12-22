package domain

// Ending a lease and spending the corresponding attempt are one decision.
// Exhaustion preserves the ready day of the last attempt.
func (j *WorkItem) Retry(lease *WorkLease, cause string, today, attemptCap int) {
	lease.Finish(j, cause, today)
	if cause == "permanent" || j.Attempts >= attemptCap {
		j.Status = "dead"
		return
	}
	j.Status = "waiting"
	j.Ready = today + min(30, 1<<(j.Attempts-1))
}

func (j *WorkItem) Redrive(run Workflow, actor string, today, day int) Fault {
	if j.Status != "dead" || run.Status != "active" {
		return Conflict
	}
	if actor == run.Owner || actor == j.LastWorker {
		return Forbidden
	}
	if day < today || day > LastWorkDay {
		return Invalid
	}
	j.Status, j.Ready, j.Attempts = "waiting", day, 0
	j.Redrives++
	return ""
}
