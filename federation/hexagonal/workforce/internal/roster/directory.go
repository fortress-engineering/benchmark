// Package roster owns the scheduling calendar and attendance records.
// A Schedule lives for one request. The host installs it only on success.
package roster

type Directory interface {
	Unit(id string) (Unit, string)
}

type Unit struct {
	Company string
	Active  bool
}

type Schedule struct {
	Now         int
	Offices     map[string]*Office
	Workers     map[string]*Worker
	Credentials map[string]*Certificate
	Leaves      map[string]*Leave
	Shifts      map[string]*Shift
}

func New() *Schedule {
	return &Schedule{
		Now:         1,
		Offices:     make(map[string]*Office),
		Workers:     make(map[string]*Worker),
		Credentials: make(map[string]*Certificate),
		Leaves:      make(map[string]*Leave),
		Shifts:      make(map[string]*Shift),
	}
}

type Office struct {
	Unit, Company, Supervisor string
	Limit                     int
	Holidays                  map[int]bool
}

type Terms struct{ Wage, Hours int }

func (t Terms) valid() bool {
	return t.Wage >= 1 && t.Wage <= 1000000 && t.Hours >= 1 && t.Hours <= 48
}

type Worker struct {
	Office, Identity, Status string
	Terms                    Terms
}

type Certificate struct {
	Worker, Activity string
	Through          int
	Status           string
}

func (s *Schedule) OpenOffice(id, unitID, supervisor string, limit int, directory Directory) string {
	if s.Offices[id] != nil {
		return "duplicate"
	}
	if limit < 1 || limit > 1000000 {
		return "invalid"
	}
	unit, code := directory.Unit(unitID)
	if code != "ok" {
		return code
	}
	if !unit.Active {
		return "conflict"
	}
	s.Offices[id] = &Office{Unit: unitID, Company: unit.Company, Supervisor: supervisor, Limit: limit, Holidays: make(map[int]bool)}
	return "ok"
}

func (s *Schedule) Hire(id, office, identity string, t Terms) string {
	if s.Workers[id] != nil {
		return "duplicate"
	}
	if s.Offices[office] == nil {
		return "missing"
	}
	for _, w := range s.Workers {
		if w.Identity == identity {
			return "duplicate"
		}
	}
	if !t.valid() {
		return "invalid"
	}
	s.Workers[id] = &Worker{Office: office, Identity: identity, Terms: t, Status: "employed"}
	return "ok"
}

func (s *Schedule) Suspend(id string, suspended bool) string {
	w := s.Workers[id]
	if w == nil {
		return "missing"
	}
	if (w.Status == "suspended") == suspended {
		return "conflict"
	}
	w.Status = "employed"
	if suspended {
		w.Status = "suspended"
	}
	return "ok"
}

func (s *Schedule) Revise(id string, t Terms) string {
	w := s.Workers[id]
	if w == nil {
		return "missing"
	}
	if w.Status != "employed" {
		return "conflict"
	}
	if !t.valid() {
		return "invalid"
	}
	w.Terms = t
	return "ok"
}

func (s *Schedule) Advance(hour int) string {
	if hour <= s.Now {
		return "stale"
	}
	if hour > lastHour+1 {
		return "invalid"
	}
	s.Now = hour
	return "ok"
}

func (s *Schedule) Certify(id, worker, activity string, through int) string {
	if s.Credentials[id] != nil {
		return "duplicate"
	}
	if s.Workers[worker] == nil {
		return "missing"
	}
	if through < dayOf(s.Now) || through > 365000 {
		return "invalid"
	}
	s.Credentials[id] = &Certificate{Worker: worker, Activity: activity, Through: through, Status: "current"}
	return "ok"
}

func (s *Schedule) Revoke(id string) string {
	c := s.Credentials[id]
	if c == nil {
		return "missing"
	}
	if c.Status != "current" {
		return "conflict"
	}
	c.Status = "revoked"
	return "ok"
}

func (s *Schedule) qualified(v *Shift) bool {
	last := dayOf(v.Planned.End - 1)
	for _, c := range s.Credentials {
		if c.Status == "current" && c.Worker == v.Worker && c.Activity == v.Activity && c.Through >= last {
			return true
		}
	}
	return false
}

func (s *Schedule) Holiday(id string, day int) string {
	o := s.Offices[id]
	if o == nil {
		return "missing"
	}
	if day < 1 || day > 365000 {
		return "invalid"
	}
	if o.Holidays[day] {
		return "duplicate"
	}
	o.Holidays[day] = true
	return "ok"
}
