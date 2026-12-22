package projects

import (
	"fmt"

	"network/wire"
)

func (s *portfolio) progress(c wire.Command) wire.Result {
	t := s.Tasks[c.ID]
	if t == nil {
		return code("missing")
	}
	p := s.Projects[t.Project]
	switch c.Op {
	case "start":
		if t.Status != "unstarted" || p.Status != "delivering" {
			return code("conflict")
		}
		if s.Today < p.Baseline[c.ID].Earliest {
			return code("early")
		}
		for ref := range t.Requires {
			prior := s.Tasks[ref]
			if prior.Accepted == 0 || prior.Accepted >= s.Today {
				return code("blocked")
			}
		}
		t.Lead, t.Start, t.Status = c.Actor, s.Today, "running"
	case "update":
		if t.Status != "running" {
			return code("conflict")
		}
		if c.Actor != t.Lead {
			return code("denied")
		}
		if c.Units <= t.Percent {
			return code("stale")
		}
		if c.Units > 100 {
			return code("invalid")
		}
		t.Percent = c.Units
		if t.Percent == 100 {
			t.Status = "ready"
		}
	case "check":
		if t.Status != "ready" {
			return code("conflict")
		}
		if c.Actor == t.Lead || c.Actor == p.Manager {
			return code("separation")
		}
		switch c.Kind {
		case "pass":
			t.Status, t.Accepted = "accepted", s.Today
		case "rework":
			t.Status, t.Percent = "running", 50
		default:
			return code("invalid")
		}
	case "activity":
		lead := t.Lead
		if lead == "" {
			lead = "-"
		}
		return row(c.ID, fmt.Sprintf("%s:%s:%d:%d:%s:%s:%d:%d:%d:%d",
			t.Project, t.Kind, t.Duration, t.Budget, t.Status, lead, t.Start, t.Percent, t.Accepted, t.Actual))
	}
	return code("ok")
}

func (s *portfolio) post(c wire.Command, call wire.Call) wire.Result {
	if _, exists := s.Costs[c.ID]; exists {
		return code("duplicate")
	}
	t := s.Tasks[c.Ref]
	if t == nil {
		return code("missing")
	}
	if t.Status != "running" && t.Status != "ready" {
		return code("conflict")
	}
	for _, cost := range s.Costs {
		if c.Key == cost.Key && t.Kind == s.Tasks[cost.Task].Kind {
			return code("duplicate")
		}
	}
	charge, result := sourceCost(call, t.Kind, c.Key, s.Projects[t.Project].Company)
	if result.Code != "ok" {
		return result
	}
	if charge < 1 || charge > 1000000 {
		return code("invalid")
	}
	if t.Actual+charge > t.Budget {
		return code("budget")
	}
	s.Costs[c.ID] = posting{Task: c.Ref, Key: c.Key, Charge: charge}
	t.Actual += charge
	return code("ok")
}

func sourceCost(call wire.Call, kind, key, company string) (int, wire.Result) {
	switch kind {
	case "labor":
		shift, result := fact(call, "roster", "record", key, 10)
		if result.Code != "ok" {
			return 0, result
		}
		if shift[3] != company {
			return 0, code("mismatch")
		}
		return number(shift[7]) * number(shift[8]), result
	case "materials":
		entry, result := fact(call, "plant", "entry", key, 7)
		if result.Code != "ok" {
			return 0, result
		}
		return number(entry[5]) + number(entry[6]), result
	case "external":
		transfer, result := fact(call, "treasury", "wire", key, 8)
		if result.Code != "ok" {
			return 0, result
		}
		if transfer[7] != "final" {
			return 0, code("waiting")
		}
		return number(transfer[1]) + number(transfer[2]), result
	default:
		panic("invalid activity kind")
	}
}

func (s *portfolio) propose(c wire.Command) wire.Result {
	if s.Changes[c.ID] != nil {
		return code("duplicate")
	}
	t := s.Tasks[c.Ref]
	if t == nil {
		return code("missing")
	}
	p := s.Projects[t.Project]
	if (t.Status != "unstarted" && t.Status != "running") || p.Status != "delivering" {
		return code("conflict")
	}
	if c.Actor != p.Manager {
		return code("denied")
	}
	if c.Amount < 1 || c.Amount > 1000000 {
		return code("invalid")
	}
	s.Changes[c.ID] = &variation{Task: c.Ref, Status: "proposed", Captured: t.Budget, Increase: c.Amount}
	return code("ok")
}

func (s *portfolio) review(c wire.Command) wire.Result {
	v := s.Changes[c.ID]
	if v == nil {
		return code("missing")
	}
	if c.Op == "variation" {
		return row(c.ID, fmt.Sprintf("%s:%d:%d:%s", v.Task, v.Captured, v.Increase, v.Status))
	}
	if v.Status != "proposed" {
		return code("conflict")
	}
	t := s.Tasks[v.Task]
	p := s.Projects[t.Project]
	if c.Actor == p.Manager {
		return code("separation")
	}
	switch c.Kind {
	case "deny":
		v.Status = "denied"
	case "accept":
		if (t.Status != "unstarted" && t.Status != "running") || p.Status != "delivering" {
			return code("conflict")
		}
		if t.Budget != v.Captured {
			return code("stale")
		}
		if p.Authorized+v.Increase > p.Budget {
			return code("budget")
		}
		p.Authorized += v.Increase
		t.Budget += v.Increase
		v.Status = "approved"
	default:
		return code("invalid")
	}
	return code("ok")
}
