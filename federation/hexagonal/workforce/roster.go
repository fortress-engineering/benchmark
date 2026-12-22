package workforce

import (
	"fmt"

	"network/group/workforce/internal/roster"
	"network/wire"
)

func schedule(s *roster.Schedule, c wire.Command, authority charter) wire.Result {
	switch c.Op {
	case "office":
		return status(s.OpenOffice(c.ID, c.Ref, c.Actor, c.Amount, authority))
	case "limit":
		return status(s.Limit(c.ID, c.Amount))
	case "person":
		return status(s.Hire(c.ID, c.Ref, c.Actor, roster.Terms{Wage: c.Amount, Hours: c.Units}))
	case "suspend", "restore":
		return status(s.Suspend(c.ID, c.Op == "suspend"))
	case "revise":
		return status(s.Revise(c.ID, roster.Terms{Wage: c.Amount, Hours: c.Units}))
	case "advance":
		return status(s.Advance(c.Day))
	case "skill":
		return status(s.Certify(c.ID, c.Ref, c.Kind, c.Day))
	case "invalidate":
		return status(s.Revoke(c.ID))
	case "holiday":
		return status(s.Holiday(c.ID, c.Day))
	case "request":
		return status(s.Request(c.ID, c.Ref, c.Day, c.Units))
	case "decide":
		return status(s.Decide(c.ID, c.Actor, c.Kind))
	case "withdraw":
		return status(s.Withdraw(c.ID))
	case "shift":
		return status(s.Vacancy(c.ID, c.Ref, c.Kind, c.Day, c.Units))
	case "offer":
		return status(s.Offer(c.ID, c.Ref))
	case "retract":
		return status(s.Retract(c.ID))
	case "publish":
		return status(s.Publish(c.ID, c.Actor))
	case "cancel":
		return status(s.Cancel(c.ID))
	case "enter":
		return status(s.Enter(c.ID, c.Actor))
	case "miss":
		return status(s.Miss(c.ID))
	case "exit":
		return status(s.Exit(c.ID, c.Actor))
	case "amend":
		return status(s.Amend(c.ID, c.Actor, c.Day, c.Units))
	case "approve":
		return status(s.Approve(c.ID, c.Ref, c.Actor, authority))
	default:
		return rosterRead(s, c)
	}
}

func rosterRead(s *roster.Schedule, c wire.Command) wire.Result {
	switch c.Op {
	case "worker":
		w := s.Workers[c.ID]
		if w == nil {
			return status("missing")
		}
		return one(c.ID, "%s:%s:%d:%d:%s", w.Office, w.Identity, w.Terms.Wage, w.Terms.Hours, w.Status)
	case "credential":
		cert := s.Credentials[c.ID]
		if cert == nil {
			return status("missing")
		}
		return one(c.ID, "%s:%s:%d:%s", cert.Worker, cert.Activity, cert.Through, cert.Status)
	case "absence":
		l := s.Leaves[c.ID]
		if l == nil {
			return status("missing")
		}
		return one(c.ID, "%s:%d:%d:%s", l.Worker, l.Period.Start, l.Period.End, l.Status)
	case "duty":
		v := s.Shifts[c.ID]
		if v == nil {
			return status("missing")
		}
		line := fmt.Sprintf("%s:%s:%d:%d:%s:%s", v.Office, v.Activity, v.Planned.Start, v.Planned.End, identifier(v.Worker), v.Status)
		if c.Version != 1 {
			line += fmt.Sprintf(":%d:%d", v.Terms.Wage, v.Terms.Hours)
		}
		return one(c.ID, "%s", line)
	case "load":
		shifts, code := s.Load(c.ID, c.Day)
		if code != "ok" {
			return status(code)
		}
		values := make(map[string]string, len(shifts))
		for id, v := range shifts {
			values[id] = fmt.Sprintf("%s:%s:%s", v.Worker, v.Activity, v.Status)
		}
		return rows(values)
	case "time":
		v := s.Shifts[c.ID]
		if v == nil {
			return status("missing")
		}
		t := v.Time()
		return one(c.ID, "%d:%d:%d:%d", v.Actual.Start, v.Actual.End, t.Worked, t.Holiday)
	case "record":
		r, code := s.Record(c.ID)
		if code != "ok" {
			return status(code)
		}
		line := fmt.Sprintf("%s:%s:%s:%s:%s:%d:%d:%d:%d", r.Worker, r.Office, r.Unit, r.Company, r.Identity, r.Actual.Start, r.Actual.End, r.Terms.Wage, r.Terms.Hours)
		if c.Version != 1 {
			line += ":" + r.Flags
		}
		return one(c.ID, "%s", line)
	case "week":
		worked, code := s.Week(c.ID, c.Day)
		if code != "ok" {
			return status(code)
		}
		values := make(map[string]string, len(worked))
		for id, t := range worked {
			values[id] = fmt.Sprintf("%d:%d", t.Worked, t.Holiday)
		}
		return rows(values)
	default:
		return status("unknown")
	}
}
