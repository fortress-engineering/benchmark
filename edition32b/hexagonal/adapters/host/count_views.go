package host

import (
	"fmt"

	"network/application"
	"network/count"
	"network/wire"
)

func countView(o *count.Office, c wire.Command) wire.Result {
	id := c.ID
	switch c.Op {
	case "due":
		rows := make(map[string]string)
		for key, i := range o.Due(c.Site) {
			rows[key] = fmt.Sprintf("%s:%d:%d:%d", i.SKU, i.Due, i.Late, i.Priority)
		}
		return wire.Result{Code: "ok", Rows: rows}
	case "tally":
		if b := o.Bins[id]; b != nil {
			return row(id, b.Sheet, b.Code, b.Status, b.First, b.Second, b.Final, b.Recorder, b.Checker, b.Resolver)
		}
	case "exposure":
		if s := o.Sheets[id]; s != nil {
			e := o.Exposure(s)
			return row(id, e.Bins, e.Unfinished, e.Contested, e.Resolved, e.Units)
		}
	case "sheet":
		if s := o.Sheets[id]; s != nil {
			fields := []any{s.Line, s.Planner, s.Opened, s.Before, s.Reserved, s.Status}
			if c.Version != 1 {
				fields = append(fields, s.Actual, s.Delta, s.Value, s.Cause, s.Analyst, s.Supervisor, s.Posted)
			}
			return row(id, fields...)
		}
	case "classify":
		if l := o.Lines[id]; l != nil {
			return row(id, l.Site, o.Rules[l.Policy].SKU, l.Due, l.Open, l.Applied, l.Exact, l.Short, l.Over)
		}
	case "report":
		if a, ok := o.Audits[id]; ok {
			fields := []any{a.Site, a.Day, a.Applied, a.Obsolete, a.Abandoned, a.Within}
			if c.Version != 1 {
				fields = append(fields, a.Net, a.Absolute, a.Largest, a.Due)
			}
			return row(id, fields...)
		}
	}
	return reply(application.Missing)
}
