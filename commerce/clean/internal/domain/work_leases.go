package domain

type WorkLease struct {
	Job, Worker, Status     string
	Start, End, FinishedDay int
	Renewed                 bool
}

func (w Worker) end(start, duration int) int {
	return min(start+duration-1, w.Through)
}

func (j *WorkItem) Claim(id, job, actor string, worker Worker, today, duration int) *WorkLease {
	j.CurrentLease, j.LastWorker, j.Status = id, actor, "leased"
	j.Attempts++
	return &WorkLease{Job: job, Worker: actor, Status: "active", Start: today, End: worker.end(today, duration)}
}

func (l WorkLease) Authorize(actor string, today int, worker Worker) Fault {
	if l.Status != "active" {
		return Conflict
	}
	if actor != l.Worker {
		return Forbidden
	}
	if today > l.End {
		return "expired"
	}
	if worker.Suspended {
		return Forbidden
	}
	return ""
}

func (l *WorkLease) Renew(worker Worker, duration int) Fault {
	if l.Renewed {
		return "limit"
	}
	end := worker.end(l.End+1, duration)
	if end == l.End {
		return "horizon"
	}
	l.End, l.Renewed = end, true
	return ""
}

func (l *WorkLease) Finish(job *WorkItem, status string, today int) {
	l.Status, l.FinishedDay = status, today
	job.CurrentLease = ""
}

type LaneHistory struct {
	Lane                                                       string
	Day, Issued, Active, Expired, Failed, Done, Occupied, Dead int
}

func (h *LaneHistory) Include(l WorkLease) {
	h.Issued++
	switch l.Status {
	case "active":
		h.Active++
		return
	case "expired":
		h.Expired++
	case "transient", "permanent":
		h.Failed++
	case "done":
		h.Done++
	}
	h.Occupied += l.FinishedDay - l.Start + 1
}
