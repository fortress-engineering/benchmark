package reconciliation

import (
	"fmt"
	"network/wire"
)

func optional(id string) string {
	if id == "" {
		return "-"
	}
	return id
}

func (r *Register) query(c wire.Command) (wire.Result, bool) {
	rows := map[string]string{}
	id := c.ID
	missing := wire.Result{Code: "missing"}
	switch c.Op {
	case "period":
		rows["current"] = fmt.Sprintf("%d:%d:%s", r.Period, r.Today, optional(r.Pending))
	case "statement":
		s := r.Statements[id]
		if s == nil {
			return missing, true
		}
		a := s.accepted()
		cash := s.Settlement
		rows[id] = fmt.Sprintf("%d:%s:%d:%s:%s:%s:%d:%d:%d", s.Period, cash.Facility, cash.Principal, cash.Maker, s.Reconciler, s.Status, a.Count, a.Applied, a.Applied-cash.Principal)
	case "proof":
		wireID, p := r.proof(id)
		if p == nil {
			return missing, true
		}
		rows[id] = fmt.Sprintf("%s:%s:%s:%d:%s:%s", wireID, p.Kind, p.Key, p.Amount, p.Status, optional(p.Reviewer))
	case "case":
		wireID, i := r.investigation(id)
		if i == nil {
			return missing, true
		}
		rows[id] = fmt.Sprintf("%s:%s:%d:%s", wireID, i.Investigator, i.Deadline, i.Status)
	case "ticket":
		t, ok := r.Tickets[id]
		if !ok {
			return missing, true
		}
		rows[id] = fmt.Sprintf("%s:%s:%d", t.Evidence, t.Actor, t.Period)
	case "queue":
		for wireID, s := range r.Statements {
			for key, i := range s.Cases {
				if i.active() {
					rows[key] = fmt.Sprintf("%s:%d:%d", wireID, i.Deadline, max(0, r.Today-i.Deadline))
				}
			}
		}
	case "register", "history":
		a := r.Closes[id]
		if a == nil {
			return missing, true
		}
		if c.Op == "register" {
			rows[id] = fmt.Sprintf("%d:%s:%d:%d:%d:%s", a.Period, a.Preparer, a.Statements, a.Corrections, a.Gross, a.Status)
		} else {
			if a.Status != "sealed" {
				return wire.Result{Code: "conflict"}, true
			}
			for wireID, s := range r.Statements {
				if s.Period != a.Period {
					continue
				}
				for key, p := range s.Evidence {
					rows[key] = fmt.Sprintf("%s:%s:%d:%s", wireID, p.Kind, p.Amount, p.Status)
				}
			}
		}
	default:
		return wire.Result{}, false
	}
	return wire.Result{Code: "ok", Rows: rows}, true
}
