// Package roster implements workforce planning and attendance use cases.
package roster

import "network/group/workforce/internal/roster/model"

// Charter is the roster's outbound port for unit lookup and sign-off.
type Charter interface {
	Unit(id string) (company, status, err string)
	Sign(id, mandate, unit, actor string, hours int) string
}

type Register struct {
	Now          int
	Offices      map[string]*model.Office
	Workers      map[string]*model.Worker
	Certificates map[string]*model.Certificate
	Leave        map[string]*model.Leave
	Shifts       model.Calendar
}

func New() *Register {
	return &Register{Now: 1, Offices: map[string]*model.Office{}, Workers: map[string]*model.Worker{}, Certificates: map[string]*model.Certificate{}, Leave: map[string]*model.Leave{}, Shifts: model.Calendar{}}
}

func (r *Register) Advance(hour int) string {
	if hour <= r.Now {
		return "stale"
	}
	if hour > model.LastHour+1 {
		return "invalid"
	}
	r.Now = hour
	return ""
}

func (r *Register) Office(id, unit, supervisor string, limit int, charter Charter) string {
	if r.Offices[id] != nil {
		return "duplicate"
	}
	if limit < 1 || limit > 1000000 {
		return "invalid"
	}
	company, status, err := charter.Unit(unit)
	if err != "" {
		return err
	}
	if status != "active" {
		return "conflict"
	}
	r.Offices[id] = &model.Office{Unit: unit, Company: company, Supervisor: supervisor, Limit: limit, Holidays: map[int]bool{}}
	return ""
}

func (r *Register) Limit(id string, limit int) string {
	o := r.Offices[id]
	if o == nil {
		return "missing"
	}
	if limit < 1 || limit > 1000000 {
		return "invalid"
	}
	if r.Shifts.Peak(id, model.Interval{Start: 1, End: model.LastHour + 1}) > limit {
		return "capacity"
	}
	o.Limit = limit
	return ""
}

func (r *Register) Person(id, office, identity string, t model.Terms) string {
	if r.Workers[id] != nil {
		return "duplicate"
	}
	if r.Offices[office] == nil {
		return "missing"
	}
	for _, w := range r.Workers {
		if w.Identity == identity {
			return "duplicate"
		}
	}
	if !t.Valid() {
		return "invalid"
	}
	r.Workers[id] = &model.Worker{Office: office, Identity: identity, Status: "employed", Terms: t}
	return ""
}

func (r *Register) Suspend(id string, suspend bool) string {
	w := r.Workers[id]
	if w == nil {
		return "missing"
	}
	if (w.Status == "suspended") == suspend {
		return "conflict"
	}
	if suspend {
		w.Status = "suspended"
	} else {
		w.Status = "employed"
	}
	return ""
}

func (r *Register) Revise(id string, t model.Terms) string {
	w := r.Workers[id]
	if w == nil {
		return "missing"
	}
	if w.Status != "employed" {
		return "conflict"
	}
	if !t.Valid() {
		return "invalid"
	}
	w.Terms = t
	return ""
}

func (r *Register) Skill(id, worker, activity string, through int) string {
	if r.Certificates[id] != nil {
		return "duplicate"
	}
	if r.Workers[worker] == nil {
		return "missing"
	}
	if !model.ValidDate(through) || through < model.Day(r.Now) {
		return "invalid"
	}
	r.Certificates[id] = &model.Certificate{Worker: worker, Activity: activity, Through: through, Status: "current"}
	return ""
}

func (r *Register) Invalidate(id string) string {
	c := r.Certificates[id]
	if c == nil {
		return "missing"
	}
	if c.Status != "current" {
		return "conflict"
	}
	c.Status = "revoked"
	return ""
}

func (r *Register) qualified(s *model.Shift) bool {
	for _, c := range r.Certificates {
		if c.Status == "current" && c.Worker == s.Worker && c.Activity == s.Activity && c.Through >= model.Day(s.Planned.End-1) {
			return true
		}
	}
	return false
}

func (r *Register) Holiday(office string, day int) string {
	o := r.Offices[office]
	if o == nil {
		return "missing"
	}
	if !model.ValidDate(day) {
		return "invalid"
	}
	if o.Holidays[day] {
		return "duplicate"
	}
	o.Holidays[day] = true
	return ""
}
