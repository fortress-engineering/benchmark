package assurance

import "network/wire"

type population struct {
	Scope, Free, Held, Destroyed, Released int
	AtRisk, Resolved, Late, Escalated      int
}

func (p population) fields() []any {
	return []any{p.Scope, p.Free, p.Held, p.Destroyed, p.Released, p.AtRisk, p.Resolved, p.Late, p.Escalated}
}

// The same partition controls admission, reporting and closure. Resolved
// holds and remedied notices still consume units of the frozen scope.
func (s *state) compliance(id string) population {
	i := s.Incidents[id]
	p := population{Scope: i.Scope}
	for _, h := range s.Holds {
		if h.Incident != id {
			continue
		}
		switch {
		case h.Status != "resolved":
			p.Held += h.Units
		case h.Decision == "destroy":
			p.Destroyed += h.Units
		default:
			p.Released += h.Units
		}
	}
	for _, n := range s.Notices {
		if s.Alerts[n.Alert].Incident != id || n.Status == "excluded" {
			continue
		}
		if n.Escalated {
			p.Escalated++
		}
		asOf := s.Today
		if n.Status == "remedied" {
			p.Resolved++
			asOf = n.Close
		} else {
			p.AtRisk++
		}
		if asOf > i.Deadline {
			p.Late++
		}
	}
	p.Free = p.Scope - p.Held - p.Destroyed - p.Released - p.AtRisk - p.Resolved
	return p
}

type costs struct {
	Proposed, Approved, Issued, Paid, Unprovided int
}

func (c costs) fields() []any {
	return []any{c.Proposed, c.Approved, c.Issued, c.Paid, c.Unprovided}
}

func (s *state) cost(id string) costs {
	i := s.Incidents[id]
	var c costs
	if i.Severity == "advisory" {
		return c
	}
	for _, n := range s.Notices {
		if s.Alerts[n.Alert].Incident != id || n.Status != "remedied" {
			continue
		}
		if n.Grant == "" {
			c.Unprovided += i.Cap
			continue
		}
		g := s.Grants[n.Grant]
		switch g.Status {
		case "proposed":
			c.Proposed += g.Amount
		case "approved":
			c.Approved += g.Amount
		case "issued":
			c.Issued += g.Amount
		case "paid":
			c.Paid += g.Amount
		}
	}
	return c
}

type audit struct {
	Incident   string
	Day        int
	Status     string
	Population population
	Costs      costs
}

func (s *state) report(c wire.Command) wire.Result {
	a, found := s.Audits[c.ID]
	if c.Op == "evidence" {
		if !found {
			return result("missing")
		}
		fields := []any{a.Incident, a.Day, a.Status}
		fields = append(fields, a.Population.fields()...)
		if c.Version != 1 {
			fields = append(fields, a.Costs.fields()...)
		}
		return row(c.ID, fields...)
	}
	if found {
		return result("duplicate")
	}
	i := s.Incidents[c.Ref]
	if i == nil {
		return result("missing")
	}
	s.Audits[c.ID] = audit{Incident: c.Ref, Day: s.Today, Status: i.Status, Population: s.compliance(c.Ref), Costs: s.cost(c.Ref)}
	return result("ok")
}
