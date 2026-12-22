package domain

type Collection struct {
	Invoice, Actor, Status        string
	PromiseDay, PromisedPrincipal int
}

func (i Receivable) Chase(invoice, actor string, today, day int) (*Collection, Fault) {
	if i.Status != "open" || today <= i.Due {
		return nil, "notdue"
	}
	if day <= today {
		return nil, Invalid
	}
	return &Collection{Invoice: invoice, Actor: actor, Status: "promised", PromiseDay: day, PromisedPrincipal: i.Base - i.PaidBase}, ""
}

func (c *Collection) Review(today int, i Receivable, b *Buyer) Fault {
	if c.Status != "promised" {
		return Conflict
	}
	if i.Status == "paid" {
		c.Status = "resolved"
		return ""
	}
	if today <= c.PromiseDay {
		return "early"
	}
	c.Status = "broken"
	b.Status = "blocked"
	return ""
}
