package workforce

import (
	"network/group/workforce/internal/roster"
	"network/group/workforce/internal/roster/model"
	"network/wire"
)

// Roster handles one independently committed workforce planning request.
func Roster(previous []byte, c wire.Command, call wire.Call) ([]byte, wire.Result) {
	r := restore("roster", previous, roster.New)
	output, err := schedule(r, c, peers{call})
	return finish("roster", previous, r, output, err)
}

func schedule(r *roster.Register, c wire.Command, p peers) (rows, string) {
	id := c.ID
	period := model.Interval{Start: c.Day, End: c.Day + c.Units}
	terms := model.Terms{Wage: c.Amount, Hours: c.Units}
	switch c.Op {
	case "office":
		return nil, r.Office(id, c.Ref, c.Actor, c.Amount, p)
	case "limit":
		return nil, r.Limit(id, c.Amount)
	case "person":
		return nil, r.Person(id, c.Ref, c.Actor, terms)
	case "suspend", "restore":
		return nil, r.Suspend(id, c.Op == "suspend")
	case "revise":
		return nil, r.Revise(id, terms)
	case "advance":
		return nil, r.Advance(c.Day)
	case "skill":
		return nil, r.Skill(id, c.Ref, c.Kind, c.Day)
	case "invalidate":
		return nil, r.Invalidate(id)
	case "holiday":
		return nil, r.Holiday(id, c.Day)
	case "request":
		return nil, r.Request(id, c.Ref, period)
	case "decide":
		return nil, r.Decide(id, c.Actor, c.Kind)
	case "withdraw":
		return nil, r.Withdraw(id)
	case "shift":
		return nil, r.Shift(id, c.Ref, c.Kind, period)
	case "offer":
		return nil, r.Offer(id, c.Ref)
	case "retract":
		return nil, r.Retract(id)
	case "publish":
		return nil, r.Publish(id, c.Actor)
	case "cancel":
		return nil, r.Cancel(id)
	case "enter":
		return nil, r.Enter(id, c.Actor)
	case "miss":
		return nil, r.Miss(id)
	case "exit":
		return nil, r.Exit(id, c.Actor)
	case "amend":
		return nil, r.Amend(id, c.Actor, period)
	case "approve":
		return nil, r.Approve(id, c.Ref, c.Actor, p)
	default:
		return rosterView(r, c)
	}
}

func rosterView(r *roster.Register, c wire.Command) (rows, string) {
	id := c.ID
	switch c.Op {
	case "worker":
		w := r.Workers[id]
		if w == nil {
			return nil, "missing"
		}
		return one(id, w.Office, w.Identity, w.Wage, w.Hours, w.Status), ""
	case "credential":
		cert := r.Certificates[id]
		if cert == nil {
			return nil, "missing"
		}
		return one(id, cert.Worker, cert.Activity, cert.Through, cert.Status), ""
	case "absence":
		l := r.Leave[id]
		if l == nil {
			return nil, "missing"
		}
		return one(id, l.Worker, l.Period.Start, l.Period.End, l.Status), ""
	case "duty":
		s := r.Shifts[id]
		if s == nil {
			return nil, "missing"
		}
		fields := []any{s.Office, s.Activity, s.Planned.Start, s.Planned.End, s.Worker, s.Status}
		if c.Version != 1 {
			fields = append(fields, s.Wage, s.Hours)
		}
		return one(id, fields...), ""
	case "time":
		s := r.Shifts[id]
		if s == nil {
			return nil, "missing"
		}
		w := s.WorkedIn(s.Planned)
		return one(id, s.Actual.Start, s.Actual.End, w.Hours, w.Holidays), ""
	case "record":
		s, o, identity, err := r.Record(id)
		if err != "" {
			return nil, err
		}
		fields := []any{s.Worker, s.Office, o.Unit, o.Company, identity, s.Actual.Start, s.Actual.End, s.Wage, s.Hours}
		if c.Version != 1 {
			fields = append(fields, s.WorkedFlags())
		}
		return one(id, fields...), ""
	case "load":
		shifts, err := r.Load(id, c.Day)
		out := rows{}
		for key, s := range shifts {
			out[key] = row(s.Worker, s.Activity, s.Status)
		}
		return out, err
	case "week":
		shifts, err := r.Week(id, c.Day)
		out := rows{}
		for key, w := range shifts {
			out[key] = row(w.Hours, w.Holidays)
		}
		return out, err
	default:
		return nil, "unknown"
	}
}
