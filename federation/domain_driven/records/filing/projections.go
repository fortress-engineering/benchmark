package filing

import (
	"fmt"
	"network/wire"
)

func (s *sender) effective(key string, period int) wire.Result {
	for id, r := range s.Returns {
		if r.Period == period && r.Status == "accepted" {
			return row(key, fmt.Sprintf("%s:%d:%d", id, r.Serial, r.Protocol))
		}
	}
	return result("missing")
}

func (s *sender) project(key string, r *taxReturn, c wire.Command) wire.Result {
	rows := make(map[string]string)
	switch c.Op {
	case "filing":
		value := fmt.Sprintf("%s:%d:%s:%s:%s", key, r.Period, r.Preparer, optional(r.Parent), r.Status)
		if c.Version != 1 {
			value += fmt.Sprintf(":%d:%d:%s", r.Protocol, r.Serial, optional(r.Reason))
		}
		return row(c.ID, value)
	case "payload":
		if r.Serial == 0 {
			return result("conflict")
		}
		return row(c.ID, r.Payload)
	case "totals":
		for kind, t := range r.totals() {
			rows[kind] = fmt.Sprintf("%d:%d:%d", t.Count, t.A, t.B)
		}
	case "chain":
		for id, version := range s.Returns {
			if version.Period == r.Period && version.Status != "void" {
				rows[id] = fmt.Sprintf("%s:%d:%s", optional(version.Parent), version.Serial, version.Status)
			}
		}
	case "delta":
		if r.Parent == "" || (r.Status != "accepted" && r.Status != "superseded") {
			return result("conflict")
		}
		diff := r.totals()
		for kind, prior := range s.Returns[r.Parent].totals() {
			t := diff[kind]
			t.A -= prior.A
			t.B -= prior.B
			diff[kind] = t
		}
		for kind, t := range diff {
			rows[kind] = fmt.Sprintf("%d:%d", t.A, t.B)
		}
	}
	return wire.Result{Code: "ok", Rows: rows}
}
