package application

import "network/internal/domain"

func (a *Assurance) capture(id string, i *domain.Incident) domain.IncidentAudit {
	audit := i.Audit(id, a.Today)
	for _, h := range a.Holds {
		if h.Incident == id {
			audit.Compliance.Include(*h)
		}
	}
	for _, n := range a.Notices {
		if n.Incident == id {
			audit.Include(*i, *n, a.Grants[n.Grant])
		}
	}
	return audit
}

func (a *Assurance) audit(id, ref string) domain.Fault {
	if a.Audits[id] != nil {
		return duplicate
	}
	i := a.Incidents[ref]
	if i == nil {
		return missing
	}
	snapshot := a.capture(ref, i)
	a.Audits[id] = &snapshot
	return ""
}

func (a *Assurance) assuranceView(c Command) Result {
	id := c.ID
	switch c.Op {
	case "case":
		return read(id, a.Incidents[id])
	case "custody":
		return read(id, a.Holds[id])
	case "noticeview":
		return read(id, a.Notices[id])
	case "grant":
		return read(id, a.Grants[id])
	case "evidence":
		return read(id, a.Audits[id])
	case "scope", "compliance", "cost":
		i := a.Incidents[id]
		if i == nil {
			return outcome(missing)
		}
		if c.Op == "scope" {
			return Result{View: i.Jobs}
		}
		audit := a.capture(id, i)
		if c.Op == "cost" {
			return read(id, &audit.Cost)
		}
		return read(id, &audit.Compliance)
	}
	return outcome(unknown)
}
