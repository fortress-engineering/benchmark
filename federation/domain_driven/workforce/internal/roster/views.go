package roster

import (
	"network/group/workforce/internal/exchange"
	"network/wire"
)

func (s *schedule) project(c wire.Command) (exchange.Rows, string) {
	id := c.ID
	switch c.Op {
	case "worker":
		w := s.Workers[id]
		if w == nil {
			return nil, "missing"
		}
		return exchange.One(id, w.Office, w.Identity, w.Terms.Wage, w.Terms.Hours, w.Status)
	case "credential":
		cert := s.Certificates[id]
		if cert == nil {
			return nil, "missing"
		}
		return exchange.One(id, cert.Worker, cert.Activity, cert.Through, cert.Status)
	case "absence":
		l := s.Leaves[id]
		if l == nil {
			return nil, "missing"
		}
		return exchange.One(id, l.Worker, l.Period.Start, l.Period.End, l.Status)
	case "load":
		if s.Offices[id] == nil {
			return nil, "missing"
		}
		if c.Day < 1 || c.Day > lastHour {
			return nil, "invalid"
		}
		rows := exchange.Rows{}
		for key, d := range s.Shifts {
			if d.Office == id && d.committed() && d.Planned.contains(c.Day) {
				rows[key] = exchange.FieldList(d.Worker, d.Activity, d.Status)
			}
		}
		return rows, ""
	case "week":
		if s.Workers[id] == nil {
			return nil, "missing"
		}
		if c.Day < 1 || c.Day > 5953 {
			return nil, "invalid"
		}
		rows := exchange.Rows{}
		for key, d := range s.Shifts {
			if d.Worker == id && d.Status == "approved" {
				work := d.Actual.clip(weekRange(c.Day))
				if work.length() > 0 {
					worked, holiday := d.hours(work)
					rows[key] = exchange.FieldList(worked, holiday)
				}
			}
		}
		return rows, ""
	case "duty", "time", "record":
		d := s.Shifts[id]
		if d == nil {
			return nil, "missing"
		}
		if c.Op == "time" {
			worked, holiday := d.hours(d.Actual)
			return exchange.One(id, d.Actual.Start, d.Actual.End, worked, holiday)
		}
		if c.Op == "duty" {
			fields := []any{d.Office, d.Activity, d.Planned.Start, d.Planned.End, d.Worker, d.Status}
			if c.Version != 1 {
				fields = append(fields, d.Frozen.Wage, d.Frozen.Hours)
			}
			return exchange.One(id, fields...)
		}
		if d.Status != "approved" {
			return nil, "conflict"
		}
		o := s.Offices[d.Office]
		fields := []any{d.Worker, d.Office, o.Unit, o.Company, s.Workers[d.Worker].Identity, d.Actual.Start, d.Actual.End, d.Frozen.Wage, d.Frozen.Hours}
		if c.Version != 1 {
			fields = append(fields, d.flags(d.Actual))
		}
		return exchange.One(id, fields...)
	}
	return nil, "unknown"
}
