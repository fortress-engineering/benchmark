package delivery

type Project struct {
	Unit, Company, Manager, Status string
	Budget, Promise, Authorized    int
	Tasks                          []string
	Baseline                       Schedule
	Start, Closed                  int
	Final                          Performance
}

type Activity struct {
	Project, Kind, Status, Lead      string
	Duration, Original, Budget       int
	Requires                         map[string]bool
	Start, Percent, Accepted, Actual int
}

func (a *Activity) Begin(today, earliest int, lead string, tasks map[string]*Activity) string {
	if today < earliest {
		return "early"
	}
	for id := range a.Requires {
		accepted := tasks[id].Accepted
		if accepted == 0 || accepted >= today {
			return "blocked"
		}
	}
	a.Lead, a.Start, a.Status = lead, today, "running"
	return ""
}

func (a *Activity) Progress(actor string, percent int) string {
	if a.Status != "running" {
		return "conflict"
	}
	if a.Lead != actor {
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
	return ""
}

func (a *Activity) Inspect(actor, manager, decision string, today int) string {
	if a.Status != "ready" {
		return "conflict"
	}
	if actor == manager || actor == a.Lead {
		return "separation"
	}
	switch decision {
	case "pass":
		a.Status, a.Accepted = "accepted", today
	case "rework":
		a.Status, a.Percent = "running", 50
	default:
		return "invalid"
	}
	return ""
}

type Posting struct {
	Task, Key string
	Charge    int
}

func (a *Activity) Charge(amount int) string {
	if amount < 1 || amount > 1000000 {
		return "invalid"
	}
	if amount+a.Actual > a.Budget {
		return "budget"
	}
	a.Actual += amount
	return ""
}

type Variation struct {
	Task, Status       string
	Captured, Increase int
}

func (a *Activity) CanChange(p *Project) bool {
	return (a.Status == "running" || a.Status == "unstarted") && p.Status == "delivering"
}

func (v *Variation) Decide(actor, decision string, task *Activity, p *Project) string {
	if v.Status != "proposed" {
		return "conflict"
	}
	if actor == p.Manager {
		return "separation"
	}
	switch decision {
	case "deny":
		v.Status = "denied"
	case "accept":
		if !task.CanChange(p) {
			return "conflict"
		}
		if task.Budget != v.Captured {
			return "stale"
		}
		if p.Authorized+v.Increase > p.Budget {
			return "budget"
		}
		task.Budget += v.Increase
		p.Authorized += v.Increase
		v.Status = "approved"
	default:
		return "invalid"
	}
	return ""
}

type Performance struct {
	Planned, Earned, Actual int
}

func (p *Project) Report(today int, tasks map[string]*Activity) Performance {
	if p.Closed != 0 {
		return p.Final
	}
	var result Performance
	for _, id := range p.Tasks {
		task := tasks[id]
		if p.Baseline[id].Finish <= today {
			result.Planned += task.Original
		}
		result.Earned += task.Budget * task.Percent / 100
		result.Actual += task.Actual
	}
	return result
}

func (r Performance) ScheduleVariance() int { return r.Earned - r.Planned }
func (r Performance) CostVariance() int     { return r.Earned - r.Actual }
