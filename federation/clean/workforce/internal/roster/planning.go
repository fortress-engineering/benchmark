package roster

import "network/group/workforce/internal/roster/model"

func (r *Register) Request(id, worker string, p model.Interval) string {
	if r.Leave[id] != nil {
		return "duplicate"
	}
	w := r.Workers[worker]
	if w == nil {
		return "missing"
	}
	if w.Status != "employed" {
		return "conflict"
	}
	if !p.Valid(r.Now, 720) {
		return "invalid"
	}
	r.Leave[id] = &model.Leave{Worker: worker, Period: p, Status: "requested"}
	return ""
}

func (r *Register) absent(worker string, p model.Interval) bool {
	for _, l := range r.Leave {
		if l.Worker == worker && l.Status == "granted" && l.Period.Intersect(p).Hours() > 0 {
			return true
		}
	}
	return false
}

func (r *Register) Decide(id, actor, decision string) string {
	l := r.Leave[id]
	if l == nil {
		return "missing"
	}
	if l.Status != "requested" {
		return "conflict"
	}
	if r.Offices[r.Workers[l.Worker].Office].Supervisor != actor {
		return "denied"
	}
	switch decision {
	case "grant":
		if r.absent(l.Worker, l.Period) || r.Shifts.PreventsLeave(l.Worker, l.Period) {
			return "overlap"
		}
		l.Status = "granted"
	case "refuse":
		l.Status = "refused"
	default:
		return "invalid"
	}
	return ""
}

func (r *Register) Withdraw(id string) string {
	l := r.Leave[id]
	if l == nil {
		return "missing"
	}
	if l.Status != "requested" && l.Status != "granted" {
		return "conflict"
	}
	if r.Now >= l.Period.Start {
		return "late"
	}
	l.Status = "withdrawn"
	return ""
}

func (r *Register) Shift(id, office, activity string, p model.Interval) string {
	if r.Shifts[id] != nil {
		return "duplicate"
	}
	if r.Offices[office] == nil {
		return "missing"
	}
	if !p.Valid(r.Now, 12) {
		return "invalid"
	}
	r.Shifts[id] = &model.Shift{Office: office, Activity: activity, Planned: p, Status: "open"}
	return ""
}

func (r *Register) Offer(id, worker string) string {
	s := r.Shifts[id]
	if s == nil {
		return "missing"
	}
	if s.Status != "open" {
		return "conflict"
	}
	w := r.Workers[worker]
	if w == nil {
		return "missing"
	}
	if w.Status != "employed" {
		return "conflict"
	}
	if r.Offices[w.Office].Company != r.Offices[s.Office].Company {
		return "mismatch"
	}
	if r.Now > s.Planned.Start {
		return "late"
	}
	s.Worker, s.Status = worker, "offered"
	return ""
}

func (r *Register) Retract(id string) string {
	s := r.Shifts[id]
	if s == nil {
		return "missing"
	}
	if s.Status != "offered" {
		return "conflict"
	}
	s.Worker, s.Status = "", "open"
	return ""
}

func (r *Register) Publish(id, actor string) string {
	s := r.Shifts[id]
	if s == nil {
		return "missing"
	}
	if s.Status != "offered" {
		return "conflict"
	}
	o := r.Offices[s.Office]
	if o.Supervisor != actor {
		return "denied"
	}
	if r.Now > s.Planned.Start {
		return "late"
	}
	w := r.Workers[s.Worker]
	if w.Status != "employed" {
		return "conflict"
	}
	if !r.qualified(s) {
		return "credential"
	}
	if r.absent(s.Worker, s.Planned) {
		return "absent"
	}
	if err := r.Shifts.Availability(s); err != "" {
		return err
	}
	if r.Shifts.Peak(s.Office, s.Planned) >= o.Limit {
		return "capacity"
	}
	s.Publish(w.Terms, o.Holidays)
	return ""
}

func (r *Register) Cancel(id string) string {
	s := r.Shifts[id]
	if s == nil {
		return "missing"
	}
	if s.Status != "open" && s.Status != "offered" && s.Status != "published" {
		return "conflict"
	}
	if r.Now > s.Planned.Start {
		return "late"
	}
	s.Status = "cancelled"
	return ""
}
