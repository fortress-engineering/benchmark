package roster

// The schedule is the consistency boundary for assignments. Publishing can
// consume capacity at one office and time from a worker based at another.
type schedule struct {
	Now          int
	Offices      map[string]*office
	Workers      map[string]*worker
	Certificates map[string]*certificate
	Leaves       map[string]*leave
	Shifts       map[string]*shift
}

func New() *schedule {
	return &schedule{Now: 1, Offices: map[string]*office{}, Workers: map[string]*worker{},
		Certificates: map[string]*certificate{}, Leaves: map[string]*leave{}, Shifts: map[string]*shift{}}
}

type office struct {
	Unit, Company, Supervisor string
	Capacity                  int
	Holidays                  map[int]bool
}

type terms struct{ Wage, Hours int }
type worker struct {
	Office, Identity, Status string
	Terms                    terms
}

type certificate struct {
	Worker, Activity string
	Through          int
	Status           string
}

func (s *schedule) openOffice(id, unit, supervisor string, limit int, lookup func(string) (string, string)) string {
	if s.Offices[id] != nil {
		return "duplicate"
	}
	if limit < 1 || limit > 1000000 {
		return "invalid"
	}
	company, code := lookup(unit)
	if code != "" {
		return code
	}
	s.Offices[id] = &office{Unit: unit, Company: company, Supervisor: supervisor, Capacity: limit, Holidays: map[int]bool{}}
	return ""
}

func (s *schedule) resize(id string, limit int) string {
	o := s.Offices[id]
	if o == nil {
		return "missing"
	}
	if limit < 1 || limit > 1000000 {
		return "invalid"
	}
	if s.peak(id, interval{}) > limit {
		return "capacity"
	}
	o.Capacity = limit
	return ""
}

func (s *schedule) holiday(id string, day int) string {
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
	return ""
}

func (t terms) valid() bool {
	return t.Wage >= 1 && t.Wage <= 1000000 && t.Hours >= 1 && t.Hours <= 48
}

func (s *schedule) hire(id, home, identity string, t terms) string {
	if s.Workers[id] != nil {
		return "duplicate"
	}
	if s.Offices[home] == nil {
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
	s.Workers[id] = &worker{Office: home, Identity: identity, Terms: t, Status: "employed"}
	return ""
}

func (w *worker) transition(from, to string) string {
	if w == nil {
		return "missing"
	}
	if w.Status != from {
		return "conflict"
	}
	w.Status = to
	return ""
}

func (w *worker) revise(t terms) string {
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
	return ""
}

func (s *schedule) advance(hour int) string {
	if hour <= s.Now {
		return "stale"
	}
	if hour > lastHour+1 {
		return "invalid"
	}
	s.Now = hour
	return ""
}

func (s *schedule) certify(id, person, activity string, day int) string {
	if s.Certificates[id] != nil {
		return "duplicate"
	}
	if s.Workers[person] == nil {
		return "missing"
	}
	if day < dateOf(s.Now) || day > 365000 {
		return "invalid"
	}
	s.Certificates[id] = &certificate{Worker: person, Activity: activity, Through: day, Status: "current"}
	return ""
}

func (c *certificate) revoke() string {
	if c == nil {
		return "missing"
	}
	if c.Status != "current" {
		return "conflict"
	}
	c.Status = "revoked"
	return ""
}

func (s *schedule) qualified(d *shift) bool {
	for _, c := range s.Certificates {
		if c.Worker == d.Worker && c.Activity == d.Activity && c.Status == "current" && c.Through >= dateOf(d.Planned.End-1) {
			return true
		}
	}
	return false
}
