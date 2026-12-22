package indemnity

type terms struct {
	Unit, Underwriter        string
	Limit, Share, Deductible int64
}

func (t terms) valid() bool {
	return t.Limit >= 1 && t.Limit <= 1_000_000 &&
		t.Share >= 1 && t.Share <= 10_000 &&
		t.Deductible >= 0 && t.Deductible < t.Limit
}

type policy struct {
	Terms      terms
	Status     string
	Start, End int
	Claims     map[string]*claim
}

type signature struct {
	Request, Actor, Mandate, Unit, Role string
	Amount                              int64
}
type sign func(signature) string

func (p *policy) bind(id, actor, mandate string, today, end int, approve sign) string {
	if p.Status != "quoted" {
		return "conflict"
	}
	if actor == p.Terms.Underwriter {
		return "separation"
	}
	if end < today || end > 365_000 {
		return "invalid"
	}
	request := signature{Request: id, Actor: actor, Mandate: mandate, Unit: p.Terms.Unit, Role: "procure", Amount: p.Terms.Limit}
	if code := approve(request); code != "ok" {
		return code
	}
	p.Start, p.End, p.Status = today, end, "bound"
	return "ok"
}

func (p *policy) lapse(today int) string {
	if p.Status != "bound" {
		return "conflict"
	}
	if today <= p.End {
		return "early"
	}
	p.Status = "expired"
	return "ok"
}

const reportingDays = 30

func (p *policy) acceptNotice(id, policyID, event, actor string, loss finding, today int) string {
	if loss.Unit != p.Terms.Unit {
		return "mismatch"
	}
	if opened := calendarDay(loss.Opened); opened < p.Start || opened > p.End {
		return "uncovered"
	}
	closed := calendarDay(loss.Closed)
	if closed > today {
		return "early"
	}
	if closed < today-reportingDays {
		return "late"
	}
	p.Claims[id] = &claim{
		Policy: policyID, Event: event, Claimant: actor, Status: "notified", Finding: loss, Payments: make(map[string]int64),
	}
	return "ok"
}

func calendarDay(hour int) int {
	return 1 + (hour-1)/24
}

// Derive balances from live claims. Superseded assessments remain in the
// audit trail but cannot consume any of the limit.
func (p *policy) exposure() (reserved, paid, available int64) {
	for _, c := range p.Claims {
		reserved += c.Reserved
		paid += c.paid()
	}
	return reserved, paid, p.Terms.Limit - reserved - paid
}

func (p *policy) adjust(c *claim, actor string, allowed int64) string {
	if c.Status != "notified" && c.Status != "reopened" {
		return "conflict"
	}
	if actor == c.Claimant || actor == p.Terms.Underwriter {
		return "separation"
	}
	if allowed < 0 || allowed > min(1_000_000, c.Finding.Loss) {
		return "invalid"
	}
	base := max(0, allowed+c.Finding.Cost-p.Terms.Deductible)
	share := (base*p.Terms.Share + 5_000) / 10_000
	_, _, available := p.exposure()
	c.Reserved = min(share, available)
	c.History = append(c.History, assessment{Adjuster: actor, Allowed: allowed, Calculated: share, Reserved: c.Reserved})
	c.Status = "assessed"
	return "ok"
}

func (p *policy) authorize(id string, c *claim, actor, mandate string, approve sign) string {
	if c.Status != "agreed" {
		return "conflict"
	}
	if !c.independent(actor, p.Terms.Underwriter) {
		return "separation"
	}
	if c.Reserved == 0 {
		return "empty"
	}
	request := signature{Request: "p/" + id, Actor: actor, Mandate: mandate, Unit: p.Terms.Unit, Role: "receive", Amount: c.Reserved}
	if code := approve(request); code != "ok" {
		return code
	}
	c.Status = "authorized"
	return "ok"
}

func (p *policy) close(today int) string {
	if p.Status != "expired" {
		return "conflict"
	}
	if today <= p.End+reportingDays {
		return "early"
	}
	for _, c := range p.Claims {
		switch c.Status {
		case "settled", "denied", "withdrawn":
		default:
			return "pending"
		}
	}
	p.Status = "closed"
	return "ok"
}

func (p *policy) totals() (denied int, paid, unused, loss int64) {
	_, paid, unused = p.exposure()
	for _, c := range p.Claims {
		if c.Status == "denied" {
			denied++
		}
		loss += c.Finding.Cost + c.Finding.Loss
	}
	return
}
