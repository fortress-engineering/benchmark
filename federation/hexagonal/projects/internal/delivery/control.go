package delivery

type Variation struct {
	Task               string
	Captured, Increase int
	Status             string
}

func (p *Portfolio) canVary(t *Task) bool {
	return (t.Status == "unstarted" || t.Status == "running") && p.Projects[t.Project].Status == "delivering"
}

func (p *Portfolio) Change(id, task, actor string, amount int) string {
	if p.Changes[id] != nil {
		return "duplicate"
	}
	t := p.Tasks[task]
	if t == nil {
		return "missing"
	}
	if !p.canVary(t) {
		return "conflict"
	}
	if p.Projects[t.Project].Manager != actor {
		return "denied"
	}
	if !positive(amount) {
		return "invalid"
	}
	p.Changes[id] = &Variation{task, t.Budget, amount, "proposed"}
	return "ok"
}

func (p *Portfolio) Decide(id, actor, kind string) string {
	v := p.Changes[id]
	if v == nil {
		return "missing"
	}
	if v.Status != "proposed" {
		return "conflict"
	}
	t := p.Tasks[v.Task]
	job := p.Projects[t.Project]
	if actor == job.Manager {
		return "separation"
	}
	if kind == "deny" {
		v.Status = "denied"
		return "ok"
	}
	if kind != "accept" {
		return "invalid"
	}
	if !p.canVary(t) {
		return "conflict"
	}
	if v.Captured != t.Budget {
		return "stale"
	}
	if job.Authorized+v.Increase > job.Budget {
		return "budget"
	}
	job.Authorized += v.Increase
	t.Budget += v.Increase
	v.Status = "approved"
	return "ok"
}

type Performance struct{ Planned, Earned, Actual int }

func (p *Portfolio) Report(id string) (Performance, string) {
	dates, code := p.Baseline(id)
	if code != "ok" {
		return Performance{}, code
	}
	if job := p.Projects[id]; job.Closed != 0 {
		return job.Final, "ok"
	}
	var result Performance
	for task, d := range dates {
		t := p.Tasks[task]
		if d.Finish <= p.Today {
			result.Planned += t.Original
		}
		result.Earned += t.Budget * t.Percent / 100
		result.Actual += t.Actual
	}
	return result, "ok"
}

func (p *Portfolio) Close(id string) string {
	job := p.Projects[id]
	if job == nil {
		return "missing"
	}
	if job.Status != "delivering" {
		return "conflict"
	}
	for task := range job.Baseline {
		if p.Tasks[task].Status != "accepted" {
			return "incomplete"
		}
	}
	for _, v := range p.Changes {
		if v.Status == "proposed" && p.Tasks[v.Task].Project == id {
			return "pending"
		}
	}
	job.Final, _ = p.Report(id)
	job.Closed, job.Status = p.Today, "closed"
	return "ok"
}

func (p *Portfolio) Certificate(id string) (*Project, string) {
	job := p.Projects[id]
	if job == nil {
		return nil, "missing"
	}
	if job.Closed == 0 {
		return nil, "conflict"
	}
	return job, "ok"
}

func (p *Portfolio) Archive(id string) string {
	job := p.Projects[id]
	if job == nil {
		return "missing"
	}
	if job.Status != "closed" {
		return "conflict"
	}
	job.Status = "archived"
	return "ok"
}
