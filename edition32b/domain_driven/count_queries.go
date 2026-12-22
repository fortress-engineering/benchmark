package main

import (
	"fmt"
	"network/decision"
	"network/wire"
)

func (o countOffice) read(c wire.Command) (wire.Result, bool) {
	p, id := o.Program, c.ID
	switch c.Op {
	case "due":
		rows := map[string]string{}
		for key, d := range p.Due(c.Site, o.Today) {
			rows[key] = fmt.Sprintf("%s:%d:%d:%d", d.SKU, d.Day, d.Late, d.Priority)
		}
		return wire.Result{Code: "ok", Rows: rows}, true
	case "tally":
		if _, b := p.Lookup(id); b != nil {
			return row(id, "%s:%s:%s:%d:%d:%d:%s:%s:%s", p.BinSheet[id], b.Code, b.Status, b.First, b.Second, b.Final, optional(b.Recorder), optional(b.Checker), optional(b.Resolver)), true
		}
	case "exposure":
		if s := p.Sheets[id]; s != nil {
			e := s.Exposure()
			return row(id, "%d:%d:%d:%d:%d", e.Bins, e.Unfinished, e.Contested, e.Resolved, e.Units), true
		}
	case "sheet":
		if s := p.Sheets[id]; s != nil {
			base := fmt.Sprintf("%s:%s:%d:%d:%d:%s", s.Line, s.Planner, s.Opened, s.Before, s.Reserved, s.Status)
			if c.Version == 1 {
				return row(id, "%s", base), true
			}
			return row(id, "%s:%d:%d:%d:%s:%s:%s:%d", base, s.Actual, s.Delta, s.Value, optional(s.Cause), optional(s.Analyst), optional(s.Supervisor), s.Posted), true
		}
	case "classify":
		if l := p.Lines[id]; l != nil {
			return row(id, "%s:%s:%d:%s:%d:%d:%d:%d", l.Site, l.Policy.SKU, l.NextDue, optional(l.Open), l.Applied, l.Exact, l.Short, l.Over), true
		}
	case "report":
		if a, ok := p.Audits[id]; ok {
			base := fmt.Sprintf("%s:%d:%d:%d:%d:%d", a.Site, a.Day, a.Applied, a.Obsolete, a.Abandoned, a.Within)
			if c.Version == 1 {
				return row(id, "%s", base), true
			}
			return row(id, "%s:%d:%d:%d:%d", base, a.Net, a.Absolute, a.Largest, a.Due), true
		}
	default:
		return wire.Result{}, false
	}
	return answer(decision.Missing), true
}
