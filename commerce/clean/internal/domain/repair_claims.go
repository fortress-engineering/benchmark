package domain

type RepairClaim struct {
	Ticket, Status, Filer, Assessor, Decider string
	Benefit, Approved                        int
}

func (t *Ticket) File(id, ticket, actor string, today int, shift *Shift) (*RepairClaim, Fault) {
	if t.Status != "closed" {
		return nil, Conflict
	}
	if t.Agreed.Benefit == 0 {
		return nil, "excluded"
	}
	if t.Claim != "" {
		return nil, "duplicate"
	}
	if today > t.ClosedDay+30 {
		return nil, "late"
	}
	if actor == t.Technician || actor == shift.Technician {
		return nil, Forbidden
	}
	t.Claim = id
	return &RepairClaim{Ticket: ticket, Benefit: t.Agreed.Benefit, Status: "filed", Filer: actor}, ""
}

func (c *RepairClaim) Assess(actor string, amount int) Fault {
	if c.Status != "filed" {
		return Conflict
	}
	if actor == c.Filer {
		return Forbidden
	}
	if amount < 0 || amount > c.Benefit {
		return Invalid
	}
	c.Approved, c.Assessor = amount, actor
	c.Status = "challenged"
	if amount == c.Benefit {
		c.Status = "settled"
	}
	return ""
}

func (c *RepairClaim) Respond(actor string, appeal bool) Fault {
	if c.Status != "challenged" {
		return Conflict
	}
	if actor != c.Filer {
		return Forbidden
	}
	c.Status = "settled"
	if appeal {
		c.Status = "appealed"
	}
	return ""
}

func (c *RepairClaim) Decide(actor string, amount int) Fault {
	if c.Status != "appealed" {
		return Conflict
	}
	if actor == c.Filer || actor == c.Assessor {
		return Forbidden
	}
	if amount < c.Approved || amount > c.Benefit {
		return Invalid
	}
	c.Approved, c.Decider, c.Status = amount, actor, "settled"
	return ""
}
