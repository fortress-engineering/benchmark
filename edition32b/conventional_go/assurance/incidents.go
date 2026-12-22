package assurance

import (
	"strings"

	"network/wire"
)

type incident struct {
	Lot, SKU, Severity, Reporter, Status string
	Opened                               int
	Coordinator                          string
	Deadline, Cap, Scope                 int
	Jobs                                 map[string]string
}

func (s *state) investigate(c wire.Command, call wire.Call) wire.Result {
	if s.Incidents[c.ID] != nil {
		return result("duplicate")
	}
	if c.Kind != "advisory" && c.Kind != "major" && c.Kind != "critical" {
		return result("invalid")
	}
	for _, i := range s.Incidents {
		if i.Lot == c.Ref && i.SKU == c.SKU {
			return result("duplicate")
		}
	}
	r := contact(call, "plant", wire.Command{Op: "trace", ID: c.Ref})
	if r.Code != "ok" {
		return r
	}
	i := &incident{Lot: c.Ref, SKU: c.SKU, Severity: c.Kind, Reporter: c.Actor, Opened: s.Today, Status: "investigating", Jobs: make(map[string]string)}
	for job, trace := range r.Rows {
		sku, details, _ := strings.Cut(trace, ":")
		if sku != c.SKU {
			continue
		}
		i.Jobs[job] = details
		fields := strings.Split(details, ":")
		if len(fields) != 4 {
			return result("disputed")
		}
		i.Scope += number(fields[3])
	}
	if i.Scope == 0 {
		return result("unexposed")
	}
	s.Incidents[c.ID] = i
	return result("ok")
}

func (s *state) manage(i *incident, c wire.Command) wire.Result {
	switch c.Op {
	case "scope":
		return wire.Result{Code: "ok", Rows: i.Jobs}
	case "case":
		fields := []any{i.Lot, i.SKU, i.Severity, i.Reporter, i.Status, i.Opened}
		if c.Version != 1 {
			fields = append(fields, i.Coordinator, i.Deadline, i.Cap, i.Scope)
		}
		return row(c.ID, fields...)
	case "authorize", "dismiss":
		if i.Status != "investigating" {
			return result("conflict")
		}
		if i.Reporter == c.Actor {
			return result("forbidden")
		}
		if c.Op == "dismiss" {
			i.Status = "dismissed"
			return result("ok")
		}
		if c.Amount < 1 || c.Amount > 100000 || c.Day < s.Today || c.Day > lastDay {
			return result("invalid")
		}
		i.Status, i.Coordinator, i.Cap, i.Deadline = "active", c.Actor, c.Amount, c.Day
	case "compliance":
		return row(c.ID, s.compliance(c.ID).fields()...)
	case "cost":
		return row(c.ID, s.cost(c.ID).fields()...)
	case "close":
		if i.Status != "active" {
			return result("conflict")
		}
		if !i.independent(c.Actor) {
			return result("forbidden")
		}
		p, cost := s.compliance(c.ID), s.cost(c.ID)
		if p.Held+p.AtRisk > 0 || cost.Proposed+cost.Approved+cost.Issued > 0 {
			return result("pending")
		}
		if i.Severity == "critical" && (p.Free > 0 || cost.Unprovided > 0) {
			return result("incomplete")
		}
		i.Status = "closed"
	}
	return result("ok")
}

func (i *incident) independent(actor string) bool {
	return actor != i.Reporter && actor != i.Coordinator
}
