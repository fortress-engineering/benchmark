package domain

type Plan struct {
	Site, SKU      string
	Safety, Target int
	Observation
}

type Observation struct{ Free, Recommended, Observed int }

func (p Plan) Valid() bool { return p.Safety >= 0 && p.Target > p.Safety }

func (p *Plan) Survey(free, capacity, today int, frozen bool) Fault {
	if frozen {
		return "frozen"
	}
	observed := Observation{Free: free, Observed: today}
	if free <= p.Safety {
		observed.Recommended = min(p.Target-free, capacity)
	}
	p.Observation = observed
	return ""
}

type Tender struct {
	Plan, Actor, Status, Winner string
	Units, Deadline             int
}

func (p *Plan) Solicit(id, actor string, units, deadline, today int) (*Tender, Fault) {
	if p.Observed != today {
		return nil, "stale"
	}
	if units <= 0 || units > p.Recommended || deadline <= today {
		return nil, Invalid
	}
	p.Recommended -= units
	return &Tender{Plan: id, Actor: actor, Units: units, Deadline: deadline, Status: "bidding"}, ""
}

func (t *Tender) Withdraw(actor string, p *Plan) Fault {
	if t.Status != "bidding" {
		return Conflict
	}
	if actor != t.Actor {
		return Forbidden
	}
	t.Status = "withdrawn"
	p.Observation = Observation{}
	return ""
}
