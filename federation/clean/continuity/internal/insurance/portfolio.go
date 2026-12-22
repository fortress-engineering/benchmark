// Package insurance defines policy terms and the claim and payment lifecycle.
package insurance

type Portfolio struct {
	Today    int64
	Policies map[string]*Policy
	Claims   map[string]*Claim
}

func New() *Portfolio {
	return &Portfolio{Today: 1, Policies: map[string]*Policy{}, Claims: map[string]*Claim{}}
}

type Terms struct {
	Unit, Underwriter        string
	Limit, Share, Deductible int64
}

func (t Terms) Valid() bool {
	return t.Limit >= 1 && t.Limit <= 1_000_000 && t.Share >= 1 && t.Share <= 10_000 && t.Deductible >= 0 && t.Deductible < t.Limit
}

type Policy struct {
	Terms
	Status     string
	Start, End int64
}

func (p *Portfolio) Advance(day int64) string {
	if day <= p.Today {
		return "stale"
	}
	if day > 365_000 {
		return "invalid"
	}
	p.Today = day
	return ""
}

func (p *Policy) CanBind(actor string, today, end int64) string {
	if p.Status != "quoted" {
		return "conflict"
	}
	if p.Underwriter == actor {
		return "separation"
	}
	if end < today || end > 365_000 {
		return "invalid"
	}
	return ""
}

func (p *Policy) Lapse(today int64) string {
	if p.Status != "bound" {
		return "conflict"
	}
	if today <= p.End {
		return "early"
	}
	p.Status = "expired"
	return ""
}

type Exposure struct{ Reserved, Paid, Available int64 }

// Claims are the single source for both cash and reservations. A payment
// moves value between them and cannot restore available cover.
func (p *Portfolio) Exposure(id string) Exposure {
	totals := Exposure{Available: p.Policies[id].Limit}
	for _, c := range p.Claims {
		if c.Policy != id {
			continue
		}
		totals.Reserved += c.Reserved
		totals.Paid += c.Paid
		totals.Available -= c.Reserved + c.Paid
	}
	return totals
}

func (p *Portfolio) Close(id string) string {
	policy := p.Policies[id]
	if policy == nil {
		return "missing"
	}
	if policy.Status != "expired" {
		return "conflict"
	}
	if p.Today <= policy.End+30 {
		return "early"
	}
	for _, c := range p.Claims {
		if c.Policy == id && c.Status != "settled" && c.Status != "denied" && c.Status != "withdrawn" {
			return "pending"
		}
	}
	policy.Status = "closed"
	return ""
}

type Statement struct {
	Claims, Denied     int
	Paid, Unused, Loss int64
}

func (p *Portfolio) Statement(id string) (Statement, string) {
	policy := p.Policies[id]
	if policy == nil {
		return Statement{}, "missing"
	}
	if policy.Status != "closed" {
		return Statement{}, "conflict"
	}
	s := Statement{Unused: policy.Limit}
	for _, c := range p.Claims {
		if c.Policy != id {
			continue
		}
		s.Claims++
		if c.Status == "denied" {
			s.Denied++
		}
		s.Loss += c.Finding.Cost + c.Finding.Loss
		s.Paid += c.Paid
		s.Unused -= c.Paid
	}
	return s, ""
}
