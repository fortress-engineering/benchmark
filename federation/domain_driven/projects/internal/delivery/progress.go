package delivery

func (p *Project) Release(actor string, authorize func(string, int) string) string {
	if p == nil {
		return "missing"
	}
	if p.Status != "scheduled" {
		return "conflict"
	}
	if actor == p.Manager {
		return "separation"
	}
	if code := authorize(p.Unit, p.Authorized); code != "ok" {
		return code
	}
	p.Status = "delivering"
	return "ok"
}

func (p *Project) StartTask(id, lead string, today int) string {
	if p == nil || p.Tasks[id] == nil {
		return "missing"
	}
	a := p.Tasks[id]
	if a.Status != "unstarted" || p.Status != "delivering" {
		return "conflict"
	}
	if today < p.Baseline[id].Earliest {
		return "early"
	}
	for prev := range a.Predecessors {
		accepted := p.Tasks[prev].Accepted
		if accepted == 0 || accepted >= today {
			return "blocked"
		}
	}
	a.Lead, a.Start, a.Status = lead, today, "running"
	return "ok"
}

func (a *Activity) Update(actor string, percent int) string {
	if a == nil {
		return "missing"
	}
	if a.Status != "running" {
		return "conflict"
	}
	if actor != a.Lead {
		return "denied"
	}
	if percent <= a.Percent {
		return "stale"
	}
	if percent > 100 {
		return "invalid"
	}
	a.Percent = percent
	if percent == 100 {
		a.Status = "ready"
	}
	return "ok"
}

func (p *Project) Check(id, actor, kind string, today int) string {
	if p == nil || p.Tasks[id] == nil {
		return "missing"
	}
	a := p.Tasks[id]
	if a.Status != "ready" {
		return "conflict"
	}
	if actor == a.Lead || actor == p.Manager {
		return "separation"
	}
	switch kind {
	case "pass":
		a.Status, a.Accepted = "accepted", today
	case "rework":
		a.Status, a.Percent = "running", 50
	default:
		return "invalid"
	}
	return "ok"
}

type Performance struct{ Planned, Earned, Actual int }

func (p *Project) Report(today int) Performance {
	if p.Closed != 0 {
		return p.Final
	}
	var totals Performance
	for id, a := range p.Tasks {
		w := p.Baseline[id]
		if w.Finish <= today {
			totals.Planned += w.OriginalBudget
		}
		totals.Earned += a.Budget * a.Percent / 100
		totals.Actual += a.Actual
	}
	return totals
}

func (p *Project) Close(today int) string {
	if p == nil {
		return "missing"
	}
	if p.Status != "delivering" {
		return "conflict"
	}
	for _, a := range p.Tasks {
		if a.Status != "accepted" {
			return "incomplete"
		}
	}
	for _, v := range p.Changes {
		if v.Status == "proposed" {
			return "pending"
		}
	}
	p.Final = p.Report(today)
	p.Status, p.Closed = "closed", today
	return "ok"
}

func (p *Project) Archive() string {
	if p == nil {
		return "missing"
	}
	if p.Status != "closed" {
		return "conflict"
	}
	p.Status = "archived"
	return "ok"
}
