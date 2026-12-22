package main

import (
	"fmt"
	"network/decision"
	"network/wire"
	"strings"
)

func (s schedulerOffice) read(c wire.Command) (wire.Result, bool) {
	id := c.ID
	b, r := s.Board, s.Catalog
	switch c.Op {
	case "plan":
		if run := r.Runs[id]; run != nil {
			rows := map[string]string{}
			for key, p := range run.Plan("") {
				rows[key] = fmt.Sprintf("%d:%d:%d:%d", p.Direct, p.Ancestors, p.Depth, p.Descendants)
			}
			return wire.Result{Code: "ok", Rows: rows}, true
		}
	case "impact":
		if run, _ := r.Lookup(id); run != nil {
			rows := map[string]string{}
			for key, p := range run.Plan(id) {
				j := run.Jobs[key]
				rows[key] = fmt.Sprintf("%s:%d:%d", j.Status, p.Depth, run.Blocking(j))
			}
			return wire.Result{Code: "ok", Rows: rows}, true
		}
	case "progress":
		if run := r.Runs[id]; run != nil {
			base := fmt.Sprintf("%s:%s:%s", run.Lane, run.Owner, run.Status)
			if c.Version == 1 {
				return row(id, "%s", base), true
			}
			p := run.Progress()
			return row(id, "%s:%d:%d:%d:%d:%d", base, p.Waiting, p.Leased, p.Dead, p.Succeeded, p.Cancelled), true
		}
	case "next":
		n, d := b.Next(id, s.Today, r)
		if d != decision.OK {
			return answer(d), true
		}
		return row(id, "%s:%d:%d", n.Job, n.Score, n.Ready), true
	case "job":
		if _, j := r.Lookup(id); j != nil {
			key := j.Key
			if j.Kind == "payment" && strings.HasPrefix(key, "P:") {
				key = "P~" + key[2:]
			}
			base := fmt.Sprintf("%s:%s:%s:%s", r.JobRun[id], j.Kind, key, j.Status)
			if c.Version == 1 {
				return row(id, "%s", base), true
			}
			return row(id, "%s:%d:%d:%d:%s", base, j.Ready, j.Attempts, j.Redrives, optional(j.Lease)), true
		}
	case "lease":
		if l := b.Leases[id]; l != nil {
			renewed := 0
			if l.Renewed {
				renewed = 1
			}
			return row(id, "%s:%s:%d:%d:%d:%s:%d", l.Job, l.Worker, l.Start, l.End, renewed, l.Status, l.Finished), true
		}
	case "history":
		if h, ok := b.Statements[id]; ok {
			base := fmt.Sprintf("%s:%d:%d:%d:%d:%d:%d", h.Lane, h.Day, h.Issued, h.Active, h.Expired, h.Failed, h.Done)
			if c.Version == 1 {
				return row(id, "%s", base), true
			}
			return row(id, "%s:%d:%d", base, h.Occupied, h.Dead), true
		}
	default:
		return wire.Result{}, false
	}
	return answer(decision.Missing), true
}
