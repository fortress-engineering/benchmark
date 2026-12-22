package domain

type Compliance struct {
	Scope, Free, Held, Destroyed, Released, AtRisk, Resolved, Late, Escalated int
}

type ReliefCost struct {
	Proposed, Approved, Issued, Paid, Unprovided int
}

// The audit owns only values. Computing current exposure and checking
// closure use the same accounting rules as the historical record.
type IncidentAudit struct {
	Incident, Status string
	Day              int
	Compliance       Compliance
	Cost             ReliefCost
}

func (i Incident) Audit(id string, today int) IncidentAudit {
	return IncidentAudit{Incident: id, Status: i.Status, Day: today, Compliance: Compliance{Scope: i.Scope, Free: i.Scope}}
}

func (c *Compliance) Include(h StockHold) {
	c.Free -= h.Units
	switch {
	case h.Status != "resolved":
		c.Held += h.Units
	case h.Decision == "destroy":
		c.Destroyed += h.Units
	default:
		c.Released += h.Units
	}
}

func (a *IncidentAudit) Include(i Incident, n Notice, g *Grant) {
	if n.Status == "excluded" {
		return
	}
	c := &a.Compliance
	c.Free--
	if n.Escalated {
		c.Escalated++
	}
	if n.Status != "remedied" {
		c.AtRisk++
		if a.Day > i.Deadline {
			c.Late++
		}
		return
	}
	c.Resolved++
	if n.Close > i.Deadline {
		c.Late++
	}
	if g == nil {
		if i.Severity != "advisory" {
			a.Cost.Unprovided += i.Cap
		}
		return
	}
	switch g.Status {
	case "proposed":
		a.Cost.Proposed += g.Amount
	case "approved":
		a.Cost.Approved += g.Amount
	case "issued":
		a.Cost.Issued += g.Amount
	case "paid":
		a.Cost.Paid += g.Amount
	}
}

func (i *Incident) Close(actor string, a IncidentAudit) Fault {
	if i.Status != "active" {
		return Conflict
	}
	if !i.Independent(actor) {
		return Forbidden
	}
	c, costs := a.Compliance, a.Cost
	if c.Held+c.AtRisk > 0 || costs.Proposed+costs.Approved+costs.Issued > 0 {
		return "pending"
	}
	if i.Severity == "critical" && (c.Free > 0 || costs.Unprovided > 0) {
		return "incomplete"
	}
	i.Status = "closed"
	return ""
}
