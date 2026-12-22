// Package containment owns the exposed population. Warehouse and outreach
// assignments consume the same frozen scope, even after resolution.
package containment

import "network/decision"

type Register struct {
	Incidents map[string]*Incident
	Alerts    map[string]*Alert
	Holds     map[string]*Hold
	Notices   map[string]*Notice
}

func New() Register {
	return Register{Incidents: map[string]*Incident{}, Alerts: map[string]*Alert{}, Holds: map[string]*Hold{}, Notices: map[string]*Notice{}}
}

type Job struct {
	SKU, Status             string
	Consumed, Good, Stocked int
}

type Factory interface {
	Trace(lot string) (map[string]Job, decision.Code)
}

type Incident struct {
	Lot, SKU, Severity, Reporter, Status, Coordinator string
	Opened, Deadline, Cap, Scope                      int
	Jobs                                              map[string]Job
}

func (r Register) Open(id, lot, sku, severity, reporter string, today int, plant Factory) decision.Code {
	if r.Incidents[id] != nil {
		return decision.Duplicate
	}
	if severity != "advisory" && severity != "major" && severity != "critical" {
		return decision.Invalid
	}
	for _, prior := range r.Incidents {
		if prior.Lot == lot && prior.SKU == sku {
			return decision.Duplicate
		}
	}
	jobs, d := plant.Trace(lot)
	if d != decision.OK {
		return d
	}
	i := &Incident{Lot: lot, SKU: sku, Severity: severity, Reporter: reporter, Status: "investigating", Opened: today, Jobs: map[string]Job{}}
	for key, j := range jobs {
		if j.SKU == sku {
			i.Jobs[key] = j
			i.Scope += j.Stocked
		}
	}
	if i.Scope == 0 {
		return "unexposed"
	}
	r.Incidents[id] = i
	return decision.OK
}

func (i *Incident) Require(status string) decision.Code {
	if i == nil {
		return decision.Missing
	}
	if i.Status != status {
		return decision.Conflict
	}
	return decision.OK
}

func (i *Incident) Authorize(actor string, cap, deadline, today int) decision.Code {
	if d := i.Require("investigating"); d != decision.OK {
		return d
	}
	if actor == i.Reporter {
		return decision.Forbidden
	}
	if cap < 1 || cap > 100000 || deadline < today || deadline > 365000 {
		return decision.Invalid
	}
	i.Status, i.Coordinator, i.Cap, i.Deadline = "active", actor, cap, deadline
	return decision.OK
}

func (i *Incident) Dismiss(actor string) decision.Code {
	if d := i.Require("investigating"); d != decision.OK {
		return d
	}
	if actor == i.Reporter {
		return decision.Forbidden
	}
	i.Status = "dismissed"
	return decision.OK
}

type Compliance struct {
	Scope, Free, Held, Destroyed, Released, AtRisk, Resolved, Late, Escalated int
}

// Excluded candidates are the only assignments that return to the pool.
// A repair's own business date takes precedence over the observation date.
func (r Register) Compliance(id string, today int) Compliance {
	i := r.Incidents[id]
	c := Compliance{Scope: i.Scope}
	for _, h := range r.Holds {
		if h.Incident != id {
			continue
		}
		switch {
		case h.Status != "resolved":
			c.Held += h.Units
		case h.Decision == "destroy":
			c.Destroyed += h.Units
		default:
			c.Released += h.Units
		}
	}
	for _, n := range r.Notices {
		if n.Incident != id || n.Status == "excluded" {
			continue
		}
		asOf := today
		if n.Status == "remedied" {
			c.Resolved++
			asOf = n.Close
		} else {
			c.AtRisk++
		}
		if asOf > i.Deadline {
			c.Late++
		}
		if n.Escalated {
			c.Escalated++
		}
	}
	c.Free = c.Scope - c.Held - c.Destroyed - c.Released - c.AtRisk - c.Resolved
	return c
}

func (i *Incident) Close(actor string, c Compliance, unpaid, unprovided bool) decision.Code {
	if d := i.Require("active"); d != decision.OK {
		return d
	}
	if actor == i.Coordinator || actor == i.Reporter {
		return decision.Forbidden
	}
	if c.Held != 0 || c.AtRisk != 0 || unpaid {
		return "pending"
	}
	if i.Severity == "critical" && (c.Free != 0 || unprovided) {
		return "incomplete"
	}
	i.Status = "closed"
	return decision.OK
}
