package indemnity

type finding struct {
	Asset, Unit            string
	Opened, Closed, Excess int
	Cost, Loss             int64
}

type assessment struct {
	Adjuster                      string
	Allowed, Calculated, Reserved int64
}

type remittance struct {
	Final     bool
	Principal int64
}

type claim struct {
	Policy, Event, Claimant, Status string
	Finding                         finding
	History                         []assessment
	Reserved                        int64
	Payments                        map[string]int64
}

func (c *claim) adjuster() string {
	if len(c.History) == 0 {
		return ""
	}
	return c.History[len(c.History)-1].Adjuster
}

func (c *claim) independent(actor, underwriter string) bool {
	return actor != underwriter && actor != c.Claimant && actor != c.adjuster()
}

func (c *claim) respond(actor, decision string) string {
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
	return "ok"
}

func (c *claim) arbitrate(actor, underwriter, ruling string) string {
	if c.Status != "disputed" {
		return "conflict"
	}
	if !c.independent(actor, underwriter) {
		return "separation"
	}
	switch ruling {
	case "uphold":
		c.Status = "agreed"
	case "revise":
		c.Status, c.Reserved = "reopened", 0
	case "deny":
		c.Status, c.Reserved = "denied", 0
	default:
		return "invalid"
	}
	return "ok"
}

func (c *claim) withdraw(actor string) string {
	if c.Status != "notified" && c.Status != "assessed" && c.Status != "reopened" {
		return "conflict"
	}
	if actor != c.Claimant {
		return "denied"
	}
	c.Status, c.Reserved = "withdrawn", 0
	return "ok"
}

func (c *claim) clear() string {
	if c.Status != "agreed" || c.Reserved != 0 {
		return "conflict"
	}
	c.Status = "settled"
	return "ok"
}

func (c *claim) credit(id string, payment remittance) string {
	if !payment.Final {
		return "waiting"
	}
	if payment.Principal > c.Reserved {
		return "excess"
	}
	c.Payments[id] = payment.Principal
	c.Reserved -= payment.Principal
	if c.Reserved == 0 {
		c.Status = "settled"
	} else {
		c.Status = "partial"
	}
	return "ok"
}

func (c *claim) paid() int64 {
	var paid int64
	for _, amount := range c.Payments {
		paid += amount
	}
	return paid
}
