package host

import (
	"fmt"
	"strings"

	"network/application"
	"network/scheduler"
	"network/wire"
)

func schedulerView(o *scheduler.Office, c wire.Command) wire.Result {
	id := c.ID
	switch c.Op {
	case "progress":
		if r := o.Runs[id]; r != nil {
			fields := []any{r.Lane, r.Owner, r.Status}
			if c.Version != 1 {
				p := o.Progress(r)
				fields = append(fields, p["waiting"], p["leased"], p["dead"], p["succeeded"], p["cancelled"])
			}
			return row(id, fields...)
		}
	case "plan":
		if r := o.Runs[id]; r != nil {
			rows := make(map[string]string)
			for key, p := range o.Plan(r) {
				rows[key] = fmt.Sprintf("%d:%d:%d:%d", p.Direct, p.Ancestors, p.Depth, p.Descendants)
			}
			return wire.Result{Code: "ok", Rows: rows}
		}
	case "impact":
		if o.Jobs[id] != nil {
			rows := make(map[string]string)
			for key, p := range o.Impact(id) {
				rows[key] = fmt.Sprintf("%s:%d:%d", p.Status, p.Depth, p.Blocking)
			}
			return wire.Result{Code: "ok", Rows: rows}
		}
	case "job":
		if j := o.Jobs[id]; j != nil {
			key := j.Key
			if j.Kind == "payment" && strings.HasPrefix(key, "P:") {
				key = "P~" + key[2:]
			}
			fields := []any{j.Run, j.Kind, key, j.Status}
			if c.Version != 1 {
				fields = append(fields, j.Ready, j.Attempts, j.Redrives, j.CurrentLease)
			}
			return row(id, fields...)
		}
	case "next":
		offer, s := o.Next(id)
		if s != application.OK {
			return reply(s)
		}
		return row(id, offer.Job, offer.Score, offer.Ready)
	case "lease":
		if l := o.Leases[id]; l != nil {
			return row(id, l.Job, l.Worker, l.Start, l.End, l.Renewed, l.Status, l.Finished)
		}
	case "history":
		if s, ok := o.Statements[id]; ok {
			fields := []any{s.Lane, s.Day, s.Issued, s.Active, s.Expired, s.Failed, s.Done}
			if c.Version != 1 {
				fields = append(fields, s.Occupied, s.Dead)
			}
			return row(id, fields...)
		}
	}
	return reply(application.Missing)
}
