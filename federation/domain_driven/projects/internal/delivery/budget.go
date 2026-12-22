package delivery

type Variation struct {
	Task, Status       string
	Captured, Increase int
}

func (b *Portfolio) Variation(id string) (*Project, *Variation) {
	for _, p := range b.Projects {
		if v := p.Changes[id]; v != nil {
			return p, v
		}
	}
	return nil, nil
}

func (p *Project) changeable(a *Activity) bool {
	return p.Status == "delivering" && (a.Status == "unstarted" || a.Status == "running")
}

func (b *Portfolio) Propose(id, ref, actor string, increase int) string {
	if _, v := b.Variation(id); v != nil {
		return "duplicate"
	}
	_, p, a := b.Activity(ref)
	if a == nil {
		return "missing"
	}
	if !p.changeable(a) {
		return "conflict"
	}
	if actor != p.Manager {
		return "denied"
	}
	if increase < 1 || increase > 1000000 {
		return "invalid"
	}
	p.Changes[id] = &Variation{Task: ref, Status: "proposed", Captured: a.Budget, Increase: increase}
	return "ok"
}

func (p *Project) Decide(id, actor, kind string) string {
	if p == nil || p.Changes[id] == nil {
		return "missing"
	}
	v := p.Changes[id]
	if v.Status != "proposed" {
		return "conflict"
	}
	if actor == p.Manager {
		return "separation"
	}
	if kind == "deny" {
		v.Status = "denied"
		return "ok"
	}
	if kind != "accept" {
		return "invalid"
	}
	a := p.Tasks[v.Task]
	if !p.changeable(a) {
		return "conflict"
	}
	if a.Budget != v.Captured {
		return "stale"
	}
	if p.Authorized+v.Increase > p.Budget {
		return "budget"
	}
	p.Authorized += v.Increase
	a.Budget += v.Increase
	v.Status = "approved"
	return "ok"
}

type Cost struct {
	Task, Key string
	Charge    int
}

func (b *Portfolio) Cost(id string) (Cost, bool) {
	for _, p := range b.Projects {
		if c, ok := p.Postings[id]; ok {
			return c, true
		}
	}
	return Cost{}, false
}

// A source belongs to its own accounting namespace. Facts retain only
// the information needed to establish eligibility and the amount.
type Fact struct {
	Company                                        string
	Wage, Hours, Materials, Labor, Principal, Toll int
	Final                                          bool
}

func (a *Activity) charge(company string, f Fact) (int, string) {
	switch a.Kind {
	case "labor":
		if company != f.Company {
			return 0, "mismatch"
		}
		return f.Wage * f.Hours, "ok"
	case "materials":
		return f.Materials + f.Labor, "ok"
	case "external":
		if !f.Final {
			return 0, "waiting"
		}
		return f.Principal + f.Toll, "ok"
	default:
		return 0, "invalid"
	}
}

func (b *Portfolio) Post(id, ref, key string, lookup func(kind, key string) (Fact, string)) string {
	if _, ok := b.Cost(id); ok {
		return "duplicate"
	}
	_, p, a := b.Activity(ref)
	if a == nil {
		return "missing"
	}
	if a.Status != "running" && a.Status != "ready" {
		return "conflict"
	}
	for _, owner := range b.Projects {
		for _, entry := range owner.Postings {
			if entry.Key == key && owner.Tasks[entry.Task].Kind == a.Kind {
				return "duplicate"
			}
		}
	}
	fact, code := lookup(a.Kind, key)
	if code != "ok" {
		return code
	}
	amount, code := a.charge(p.Company, fact)
	if code != "ok" {
		return code
	}
	if amount < 1 || amount > 1000000 {
		return "invalid"
	}
	if a.Actual+amount > a.Budget {
		return "budget"
	}
	a.Actual += amount
	p.Postings[id] = Cost{Task: ref, Key: key, Charge: amount}
	return "ok"
}
