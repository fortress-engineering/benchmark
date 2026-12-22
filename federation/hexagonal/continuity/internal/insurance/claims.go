package insurance

type Finding struct {
	Asset, Unit                string
	Opened, Closed, Cost, Loss int64
}

type Findings interface {
	Finding(event string) (Finding, string)
}

type Claim struct {
	Policy, Event, Claimant, Status string
	Finding                         Finding
	History                         []Assessment
	Reserved, Paid                  int64
	Payments                        map[string]int64
}

type Assessment struct {
	Adjuster                      string
	Allowed, Calculated, Reserved int64
}

func (c *Claim) Adjuster() string {
	if len(c.History) == 0 {
		return ""
	}
	return c.History[len(c.History)-1].Adjuster
}

func calendarDay(hour int64) int64 { return (hour-1)/24 + 1 }

func (b *Book) Notify(id, policy, event, claimant string, findings Findings) string {
	if b.Claims[id] != nil {
		return "duplicate"
	}
	p := b.Policies[policy]
	if p == nil {
		return "missing"
	}
	if p.Status != "bound" && p.Status != "expired" {
		return "conflict"
	}
	for _, claim := range b.Claims {
		if claim.Event == event {
			return "duplicate"
		}
	}
	if claimant == p.Underwriter {
		return "separation"
	}
	f, code := findings.Finding(event)
	if code != "" {
		return code
	}
	if f.Unit != p.Unit {
		return "mismatch"
	}
	if day := calendarDay(f.Opened); day < p.Start || day > p.End {
		return "uncovered"
	}
	closed := calendarDay(f.Closed)
	if closed > b.Today {
		return "early"
	}
	if closed < b.Today-30 {
		return "late"
	}
	b.Claims[id] = &Claim{Policy: policy, Event: event, Claimant: claimant, Status: "notified", Finding: f, Payments: make(map[string]int64)}
	return ""
}

func (b *Book) Adjust(id, actor string, allowed int64) string {
	c := b.Claims[id]
	if c == nil {
		return "missing"
	}
	if c.Status != "notified" && c.Status != "reopened" {
		return "conflict"
	}
	p := b.Policies[c.Policy]
	if actor == c.Claimant || actor == p.Underwriter {
		return "separation"
	}
	if allowed < 0 || allowed > min(int64(1_000_000), c.Finding.Loss) {
		return "invalid"
	}
	base := max(0, allowed+c.Finding.Cost-p.Deductible)
	calculated := (base*p.Share + 5000) / 10000
	exposure, _ := b.Exposure(c.Policy)
	c.Reserved = min(exposure.Available, calculated)
	c.History = append(c.History, Assessment{actor, allowed, calculated, c.Reserved})
	c.Status = "assessed"
	return ""
}

func (b *Book) Respond(id, actor, answer string) string {
	c := b.Claims[id]
	if c == nil {
		return "missing"
	}
	if c.Status != "assessed" {
		return "conflict"
	}
	if c.Claimant != actor {
		return "denied"
	}
	switch answer {
	case "agree":
		c.Status = "agreed"
	case "object":
		c.Status = "disputed"
	default:
		return "invalid"
	}
	return ""
}

func (b *Book) interested(c *Claim, actor string) bool {
	return actor == c.Claimant || actor == b.Policies[c.Policy].Underwriter || actor == c.Adjuster()
}

func (b *Book) Arbitrate(id, actor, decision string) string {
	c := b.Claims[id]
	if c == nil {
		return "missing"
	}
	if c.Status != "disputed" {
		return "conflict"
	}
	if b.interested(c, actor) {
		return "separation"
	}
	switch decision {
	case "uphold":
		c.Status = "agreed"
	case "revise":
		c.Reserved, c.Status = 0, "reopened"
	case "deny":
		c.Reserved, c.Status = 0, "denied"
	default:
		return "invalid"
	}
	return ""
}

func (b *Book) Withdraw(id, actor string) string {
	c := b.Claims[id]
	if c == nil {
		return "missing"
	}
	if c.Status != "notified" && c.Status != "assessed" && c.Status != "reopened" {
		return "conflict"
	}
	if actor != c.Claimant {
		return "denied"
	}
	c.Status, c.Reserved = "withdrawn", 0
	return ""
}
