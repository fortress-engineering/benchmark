package domain

const LastWorkDay = 365000

type WorkLane struct {
	Concurrency, Duration, AttemptCap, Capacity int
	Paused                                      bool
}

func (l WorkLane) Valid() bool {
	return l.Concurrency >= 1 && l.Concurrency <= 100 && l.Duration >= 1 && l.Duration <= 30 &&
		l.AttemptCap >= 1 && l.AttemptCap <= 12 && l.Capacity >= 1 && l.Capacity <= 1000
}

type Workflow struct {
	Lane, Owner, Status string
	Graph               Dependencies
}

type WorkAction string

func (a WorkAction) Valid() bool {
	switch a {
	case "payment", "dock", "label", "payVendor", "restock", "sale", "repair", "produce", "freight", "receipt", "relief", "hire":
		return true
	}
	return false
}

type WorkItem struct {
	Run                                 string
	Kind                                WorkAction
	Key, Status                         string
	Priority, Ready, Attempts, Redrives int
	CurrentLease, LastWorker            string
}

type WorkItems map[string]*WorkItem

func (r *Workflow) Add(id string, item *WorkItem, jobs WorkItems, today, capacity int) Fault {
	if r.Status != "draft" {
		return Conflict
	}
	if !item.Kind.Valid() || item.Priority < 1 || item.Priority > 100 || item.Ready < today || item.Ready > LastWorkDay {
		return Invalid
	}
	for other := range r.Graph {
		j := jobs[other]
		if j.Kind == item.Kind && j.Key == item.Key {
			return "duplicate"
		}
	}
	if len(r.Graph) >= capacity {
		return "limit"
	}
	r.Graph[id] = make(map[string]bool)
	item.Status = "waiting"
	jobs[id] = item
	return ""
}

func (r *Workflow) Publish(actor string) Fault {
	if r.Status != "draft" {
		return Conflict
	}
	if actor != r.Owner {
		return Forbidden
	}
	if len(r.Graph) == 0 {
		return "empty"
	}
	r.Status = "active"
	return ""
}

func (r *Workflow) Cancel(actor string, jobs WorkItems) Fault {
	if r.Status != "draft" && r.Status != "active" {
		return Conflict
	}
	if actor != r.Owner {
		return Forbidden
	}
	if r.Progress(jobs).Leased > 0 {
		return "busy"
	}
	for id := range r.Graph {
		if jobs[id].Status != "succeeded" {
			jobs[id].Status = "cancelled"
		}
	}
	r.Status = "cancelled"
	return ""
}

type WorkflowProgress struct {
	Lane, Owner, Status                         string
	Waiting, Leased, Dead, Succeeded, Cancelled int
}

func (r Workflow) Progress(jobs WorkItems) WorkflowProgress {
	p := WorkflowProgress{Lane: r.Lane, Owner: r.Owner, Status: r.Status}
	for id := range r.Graph {
		switch jobs[id].Status {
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

func (r *Workflow) Complete(id string, jobs WorkItems) {
	jobs[id].Status = "succeeded"
	if r.Progress(jobs).Succeeded == len(r.Graph) {
		r.Status = "complete"
	}
}
