package depot

import "network/application"

type Claim struct {
	Ticket, Status, Filer, Assessor string
	Benefit, Approved               int
}

func (d *Depot) File(id, ticket, actor string) application.Status {
	if d.Claims[id] != nil {
		return application.Duplicate
	}
	t := d.Tickets[ticket]
	if s := t.require("closed"); s != application.OK {
		return s
	}
	if t.Agreed.Benefit == 0 {
		return "excluded"
	}
	if t.Claim != "" {
		return application.Duplicate
	}
	if d.Today > t.ClosedDay+30 {
		return "late"
	}
	if actor == t.Technician || actor == d.Shifts[t.Visit].Technician {
		return application.Forbidden
	}
	d.Claims[id] = &Claim{Ticket: ticket, Status: "filed", Filer: actor, Benefit: t.Agreed.Benefit}
	t.Claim = id
	return application.OK
}

func (c *Claim) require(status string) application.Status {
	if c == nil {
		return application.Missing
	}
	if c.Status != status {
		return application.Conflict
	}
	return application.OK
}

func (d *Depot) Assess(id, actor string, amount int) application.Status {
	c := d.Claims[id]
	if s := c.require("filed"); s != application.OK {
		return s
	}
	if actor == c.Filer {
		return application.Forbidden
	}
	if amount < 0 || amount > c.Benefit {
		return application.Invalid
	}
	c.Assessor, c.Approved, c.Status = actor, amount, "challenged"
	if amount == c.Benefit {
		c.Status = "settled"
	}
	return application.OK
}

func (c *Claim) respond(actor, next string) application.Status {
	if s := c.require("challenged"); s != application.OK {
		return s
	}
	if actor != c.Filer {
		return application.Forbidden
	}
	c.Status = next
	return application.OK
}

func (d *Depot) Appeal(id, actor string) application.Status {
	return d.Claims[id].respond(actor, "appealed")
}

func (d *Depot) Accept(id, actor string) application.Status {
	return d.Claims[id].respond(actor, "settled")
}

func (d *Depot) Decide(id, actor string, amount int) application.Status {
	c := d.Claims[id]
	if s := c.require("appealed"); s != application.OK {
		return s
	}
	if actor == c.Filer || actor == c.Assessor {
		return application.Forbidden
	}
	if amount < c.Approved || amount > c.Benefit {
		return application.Invalid
	}
	c.Approved, c.Status = amount, "settled"
	return application.OK
}
