package delivery

type ReleaseAuthority interface {
	SignRelease(id, actor, mandate, unit string, cost int) string
}

func (p *Portfolio) Release(id, actor, mandate string, authority ReleaseAuthority) string {
	job := p.Projects[id]
	if job == nil {
		return "missing"
	}
	if job.Status != "scheduled" {
		return "conflict"
	}
	if actor == job.Manager {
		return "separation"
	}
	if code := authority.SignRelease(id, actor, mandate, job.Unit, job.Authorized); code != "ok" {
		return code
	}
	job.Status = "delivering"
	return "ok"
}

func (p *Portfolio) Start(id, lead string) string {
	t := p.Tasks[id]
	if t == nil {
		return "missing"
	}
	job := p.Projects[t.Project]
	if t.Status != "unstarted" || job.Status != "delivering" {
		return "conflict"
	}
	if p.Today < job.Baseline[id].Earliest {
		return "early"
	}
	for dep := range t.Requires {
		before := p.Tasks[dep]
		if before.Status != "accepted" || before.Accepted >= p.Today {
			return "blocked"
		}
	}
	t.Lead, t.Start, t.Status = lead, p.Today, "running"
	return "ok"
}

func (p *Portfolio) Update(id, actor string, percent int) string {
	t := p.Tasks[id]
	if t == nil {
		return "missing"
	}
	if t.Status != "running" {
		return "conflict"
	}
	if actor != t.Lead {
		return "denied"
	}
	if percent <= t.Percent {
		return "stale"
	}
	if percent > 100 {
		return "invalid"
	}
	t.Percent = percent
	if percent == 100 {
		t.Status = "ready"
	}
	return "ok"
}

func (p *Portfolio) Check(id, actor, kind string) string {
	t := p.Tasks[id]
	if t == nil {
		return "missing"
	}
	if t.Status != "ready" {
		return "conflict"
	}
	if actor == t.Lead || actor == p.Projects[t.Project].Manager {
		return "separation"
	}
	switch kind {
	case "pass":
		t.Accepted, t.Status = p.Today, "accepted"
	case "rework":
		t.Percent, t.Status = 50, "running"
	default:
		return "invalid"
	}
	return "ok"
}

type Cost struct {
	Task, Key string
	Charge    int
}

type CostSources interface {
	Shift(key string) (company string, wage, hours int, code string)
	Entry(key string) (materials, labor int, code string)
	Payment(key string) (principal, toll int, final bool, code string)
}

func (p *Portfolio) charge(t *Task, key string, sources CostSources) (int, string) {
	switch t.Kind {
	case "labor":
		company, wage, hours, code := sources.Shift(key)
		if code != "ok" {
			return 0, code
		}
		if company != p.Projects[t.Project].Company {
			return 0, "mismatch"
		}
		return wage * hours, "ok"
	case "materials":
		materials, labor, code := sources.Entry(key)
		return materials + labor, code
	case "external":
		principal, toll, final, code := sources.Payment(key)
		if code != "ok" {
			return 0, code
		}
		if !final {
			return 0, "waiting"
		}
		return principal + toll, "ok"
	default:
		panic("bad activity kind")
	}
}

func (p *Portfolio) Post(id, task, key string, sources CostSources) string {
	if p.Costs[id] != nil {
		return "duplicate"
	}
	t := p.Tasks[task]
	if t == nil {
		return "missing"
	}
	if t.Status != "running" && t.Status != "ready" {
		return "conflict"
	}
	for _, post := range p.Costs {
		if key == post.Key && t.Kind == p.Tasks[post.Task].Kind {
			return "duplicate"
		}
	}
	charge, code := p.charge(t, key, sources)
	if code != "ok" {
		return code
	}
	if !positive(charge) {
		return "invalid"
	}
	if charge+t.Actual > t.Budget {
		return "budget"
	}
	p.Costs[id] = &Cost{task, key, charge}
	t.Actual += charge
	return "ok"
}
