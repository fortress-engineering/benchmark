// Package assurance coordinates containment of a frozen population of
// potentially exposed units. Warehouse placement cannot establish ancestry.
package assurance

import "network/application"

type Office struct {
	Today     int
	Incidents map[string]*Incident
	Alerts    map[string]*Alert
	Holds     map[string]*Hold
	Notices   map[string]*Notice
	Grants    map[string]*Grant
	Audits    map[string]*Audit
}

func New() *Office {
	return &Office{
		Today:     1,
		Incidents: make(map[string]*Incident), Alerts: make(map[string]*Alert),
		Holds: make(map[string]*Hold), Notices: make(map[string]*Notice),
		Grants: make(map[string]*Grant), Audits: make(map[string]*Audit),
	}
}

const lastDay = 365000

func (o *Office) Advance(day int) application.Status {
	if day <= o.Today || day > lastDay {
		return "stale"
	}
	o.Today = day
	return application.OK
}

type Incident struct {
	Lot, SKU, Severity, Reporter, Status, Coordinator string
	Opened, Deadline, Cap, Scope                      int
	Jobs                                              map[string]Production
}

func (o *Office) Investigate(id, lot, sku, severity, reporter string, factory Traceability) application.Status {
	if o.Incidents[id] != nil {
		return application.Duplicate
	}
	if severity != "advisory" && severity != "major" && severity != "critical" {
		return application.Invalid
	}
	for _, i := range o.Incidents {
		if i.Lot == lot && i.SKU == sku {
			return application.Duplicate
		}
	}
	jobs, status := factory.Trace(lot)
	if status != application.OK {
		return status
	}
	incident := &Incident{Lot: lot, SKU: sku, Severity: severity, Reporter: reporter,
		Opened: o.Today, Status: "investigating", Jobs: make(map[string]Production)}
	for key, j := range jobs {
		if j.SKU == sku {
			incident.Jobs[key] = j
			incident.Scope += j.Stocked
		}
	}
	if incident.Scope == 0 {
		return "unexposed"
	}
	o.Incidents[id] = incident
	return application.OK
}

func (i *Incident) review(actor string) application.Status {
	if i == nil {
		return application.Missing
	}
	if i.Status != "investigating" {
		return application.Conflict
	}
	if actor == i.Reporter {
		return application.Forbidden
	}
	return application.OK
}

func (o *Office) Authorize(id, actor string, cap, deadline int) application.Status {
	i := o.Incidents[id]
	if s := i.review(actor); s != application.OK {
		return s
	}
	if cap < 1 || cap > 100000 || deadline < o.Today || deadline > lastDay {
		return application.Invalid
	}
	i.Status, i.Coordinator, i.Deadline, i.Cap = "active", actor, deadline, cap
	return application.OK
}

func (i *Incident) Dismiss(actor string) application.Status {
	if s := i.review(actor); s != application.OK {
		return s
	}
	i.Status = "dismissed"
	return application.OK
}

func (i *Incident) active() application.Status {
	if i == nil {
		return application.Missing
	}
	if i.Status != "active" {
		return application.Conflict
	}
	return application.OK
}

func (i *Incident) independent(actor string) bool {
	return actor != i.Reporter && actor != i.Coordinator
}

func (o *Office) Close(id, actor string) application.Status {
	i := o.Incidents[id]
	if s := i.active(); s != application.OK {
		return s
	}
	if !i.independent(actor) {
		return application.Forbidden
	}
	c, cost := o.Compliance(id), o.Cost(id)
	if c.Held+c.AtRisk > 0 || cost.Proposed+cost.Approved+cost.Issued > 0 {
		return "pending"
	}
	if i.Severity == "critical" && (c.Free > 0 || cost.Unprovided > 0) {
		return "incomplete"
	}
	i.Status = "closed"
	return application.OK
}
