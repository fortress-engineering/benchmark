package recourse

import "network/decision"

type Claim struct {
	Ticket, Status, Filer, Assessor, Decider string
	Benefit, Initial, Approved               int
}

func (l Ledger) File(id, ref, actor string, today int, eligible decision.Code) decision.Code {
	if l.Claims[id] != nil {
		return decision.Duplicate
	}
	if eligible != decision.OK {
		return eligible
	}
	i := l.Invoices[ref]
	if i.Benefit == 0 {
		return "excluded"
	}
	if i.Claim != "" {
		return decision.Duplicate
	}
	if today > i.Closed+30 {
		return "late"
	}
	if actor == i.Technician || actor == i.Diagnostician {
		return decision.Forbidden
	}
	l.Claims[id] = &Claim{Ticket: ref, Status: "filed", Filer: actor, Benefit: i.Benefit}
	i.Claim = id
	return decision.OK
}
func (c *Claim) Assess(actor string, amount int) decision.Code {
	if c == nil {
		return decision.Missing
	}
	if c.Status != "filed" {
		return decision.Conflict
	}
	if actor == c.Filer {
		return decision.Forbidden
	}
	if amount < 0 || amount > c.Benefit {
		return decision.Invalid
	}
	c.Assessor, c.Approved, c.Initial = actor, amount, amount
	c.Status = "challenged"
	if amount == c.Benefit {
		c.Status = "settled"
	}
	return decision.OK
}

func (c *Claim) Respond(actor string, appeal bool) decision.Code {
	if c == nil {
		return decision.Missing
	}
	if c.Status != "challenged" {
		return decision.Conflict
	}
	if actor != c.Filer {
		return decision.Forbidden
	}
	if appeal {
		c.Status = "appealed"
	} else {
		c.Status = "settled"
	}
	return decision.OK
}
func (c *Claim) Decide(actor string, amount int) decision.Code {
	if c == nil {
		return decision.Missing
	}
	if c.Status != "appealed" {
		return decision.Conflict
	}
	if actor == c.Filer || actor == c.Assessor {
		return decision.Forbidden
	}
	if amount < c.Initial || amount > c.Benefit {
		return decision.Invalid
	}
	c.Approved, c.Decider, c.Status = amount, actor, "settled"
	return decision.OK
}
