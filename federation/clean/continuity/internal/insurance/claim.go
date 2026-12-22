package insurance

// Finding freezes the evidence obtained at notification, including direct
// loss before any adjustment, deductible or aggregate cap.
type Finding struct {
	Asset, Unit                        string
	Opened, Closed, Excess, Cost, Loss int64
}

func (f Finding) Covered(policy *Policy, today int64) string {
	if f.Unit != policy.Unit {
		return "mismatch"
	}
	open, close := 1+(f.Opened-1)/24, 1+(f.Closed-1)/24
	if open < policy.Start || open > policy.End {
		return "uncovered"
	}
	if close > today {
		return "early"
	}
	if close < today-30 {
		return "late"
	}
	return ""
}

type Assessment struct {
	Adjuster                           string
	Allowed, CalculatedShare, Reserved int64
}

type Claim struct {
	Policy, Event, Claimant, Status string
	Finding                         Finding
	History                         []Assessment
	Reserved, Paid                  int64
	Payments                        map[string]int64
}

func (c *Claim) Adjuster() string {
	if len(c.History) == 0 {
		return ""
	}
	return c.History[len(c.History)-1].Adjuster
}

func (p *Portfolio) Adjust(id, actor string, allowed int64) string {
	c := p.Claims[id]
	if c == nil {
		return "missing"
	}
	if c.Status != "notified" && c.Status != "reopened" {
		return "conflict"
	}
	policy := p.Policies[c.Policy]
	if actor == c.Claimant || actor == policy.Underwriter {
		return "separation"
	}
	if allowed < 0 || allowed > min(1_000_000, c.Finding.Loss) {
		return "invalid"
	}
	base := max(0, allowed+c.Finding.Cost-policy.Deductible)
	share := (base*policy.Share + 5_000) / 10_000
	c.Reserved = min(p.Exposure(c.Policy).Available, share)
	c.History = append(c.History, Assessment{Adjuster: actor, Allowed: allowed, CalculatedShare: share, Reserved: c.Reserved})
	c.Status = "assessed"
	return ""
}

func (c *Claim) Respond(actor, decision string) string {
	if c.Status != "assessed" {
		return "conflict"
	}
	if actor != c.Claimant {
		return "denied"
	}
	switch decision {
	case "agree":
		c.Status = "agreed"
	case "object":
		c.Status = "disputed"
	default:
		return "invalid"
	}
	return ""
}

func (c *Claim) independent(actor, underwriter string) bool {
	return actor != underwriter && actor != c.Claimant && actor != c.Adjuster()
}

func (c *Claim) Arbitrate(actor, underwriter, decision string) string {
	if c.Status != "disputed" {
		return "conflict"
	}
	if !c.independent(actor, underwriter) {
		return "separation"
	}
	switch decision {
	case "uphold":
		c.Status = "agreed"
	case "revise":
		c.Status, c.Reserved = "reopened", 0
	case "deny":
		c.Status, c.Reserved = "denied", 0
	default:
		return "invalid"
	}
	return ""
}

func (c *Claim) Withdraw(actor string) string {
	if c.Status != "notified" && c.Status != "assessed" && c.Status != "reopened" {
		return "conflict"
	}
	if actor != c.Claimant {
		return "denied"
	}
	c.Status, c.Reserved = "withdrawn", 0
	return ""
}

func (c *Claim) CanAuthorize(actor, underwriter string) string {
	if c.Status != "agreed" {
		return "conflict"
	}
	if !c.independent(actor, underwriter) {
		return "separation"
	}
	if c.Reserved == 0 {
		return "empty"
	}
	return ""
}

func (c *Claim) Clear() string {
	if c.Status != "agreed" || c.Reserved != 0 {
		return "conflict"
	}
	c.Status = "settled"
	return ""
}

func (c *Claim) Apply(wire string, principal int64) string {
	if principal > c.Reserved {
		return "excess"
	}
	c.Payments[wire] = principal
	c.Reserved -= principal
	c.Paid += principal
	c.Status = "partial"
	if c.Reserved == 0 {
		c.Status = "settled"
	}
	return ""
}
