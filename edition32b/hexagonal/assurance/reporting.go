package assurance

import "network/application"

type Compliance struct {
	Scope, Free, Held, Destroyed, Released, AtRisk, Resolved, Late, Escalated int
}

// Every hold permanently consumes scope. Only a ruled-out candidate
// releases its place, regardless of the eventual remediation outcome.
func (o *Office) Compliance(id string) Compliance {
	i := o.Incidents[id]
	c := Compliance{Scope: i.Scope, Free: i.Scope}
	for _, h := range o.Holds {
		if h.Incident != id {
			continue
		}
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
	for _, n := range o.Notices {
		if o.incidentOf(n) != id || n.Status == "excluded" {
			continue
		}
		c.Free--
		if n.Escalated {
			c.Escalated++
		}
		asOf := o.Today
		if n.Status == "remedied" {
			c.Resolved++
			asOf = n.CloseDay
		} else {
			c.AtRisk++
		}
		if asOf > i.Deadline {
			c.Late++
		}
	}
	return c
}

type Cost struct {
	Proposed, Approved, Issued, Paid, Unprovided int
}

func (o *Office) Cost(id string) Cost {
	i := o.Incidents[id]
	var cost Cost
	for _, n := range o.Notices {
		if n.Status != "remedied" || o.incidentOf(n) != id {
			continue
		}
		if n.Grant == "" {
			if i.Severity != "advisory" {
				cost.Unprovided += i.Cap
			}
			continue
		}
		g := o.Grants[n.Grant]
		switch g.Status {
		case "proposed":
			cost.Proposed += g.Amount
		case "approved":
			cost.Approved += g.Amount
		case "issued":
			cost.Issued += g.Amount
		case "paid":
			cost.Paid += g.Amount
		}
	}
	return cost
}

type Audit struct {
	Incident, Status string
	Day              int
	Compliance       Compliance
	Cost             Cost
}

func (o *Office) Audit(id, ref string) application.Status {
	if o.Audits[id] != nil {
		return application.Duplicate
	}
	i := o.Incidents[ref]
	if i == nil {
		return application.Missing
	}
	o.Audits[id] = &Audit{Incident: ref, Status: i.Status, Day: o.Today,
		Compliance: o.Compliance(ref), Cost: o.Cost(ref)}
	return application.OK
}
