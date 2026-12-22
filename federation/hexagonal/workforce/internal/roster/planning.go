package roster

import "strings"

type Shift struct {
	Office, Activity, Worker, Status string
	Planned, Actual                  Interval
	Terms                            Terms
	Holidays                         string // Indexed from Planned.Start, frozen on publication.
}

func (v *Shift) committed() bool {
	switch v.Status {
	case "published", "working", "filed", "approved":
		return true
	}
	return false
}

func (s *Schedule) Vacancy(id, office, activity string, start, duration int) string {
	if s.Shifts[id] != nil {
		return "duplicate"
	}
	if s.Offices[office] == nil {
		return "missing"
	}
	period := Interval{start, start + duration}
	if !period.valid(s.Now, 12) {
		return "invalid"
	}
	s.Shifts[id] = &Shift{Office: office, Activity: activity, Planned: period, Status: "open"}
	return "ok"
}

func (s *Schedule) Offer(id, worker string) string {
	v := s.Shifts[id]
	if v == nil {
		return "missing"
	}
	if v.Status != "open" {
		return "conflict"
	}
	w := s.Workers[worker]
	if w == nil {
		return "missing"
	}
	if w.Status != "employed" {
		return "conflict"
	}
	if s.Offices[v.Office].Company != s.Offices[w.Office].Company {
		return "mismatch"
	}
	if s.Now > v.Planned.Start {
		return "late"
	}
	v.Worker, v.Status = worker, "offered"
	return "ok"
}

func (s *Schedule) Retract(id string) string {
	v := s.Shifts[id]
	if v == nil {
		return "missing"
	}
	if v.Status != "offered" {
		return "conflict"
	}
	v.Worker, v.Status = "", "open"
	return "ok"
}

func (s *Schedule) Cancel(id string) string {
	v := s.Shifts[id]
	if v == nil {
		return "missing"
	}
	if v.Status != "open" && v.Status != "offered" && v.Status != "published" {
		return "conflict"
	}
	if s.Now > v.Planned.Start {
		return "late"
	}
	v.Status = "cancelled"
	return "ok"
}

// A later conflict in map traversal can take precedence over a short gap.
// Accumulate the weaker constraints until overlap has been excluded globally.
func (s *Schedule) checkWorkload(candidate *Shift) string {
	weekly := map[int]int{}
	count := func(period Interval) {
		for hour := period.Start; hour < period.End; hour++ {
			weekly[weekOf(hour)]++
		}
	}
	plan := candidate.Planned
	count(plan)
	shortRest := false
	for _, v := range s.Shifts {
		if v.Worker != candidate.Worker || !v.committed() {
			continue
		}
		if plan.overlaps(v.Planned) {
			return "overlap"
		}
		if plan.Start-v.Planned.End < 10 && v.Planned.Start-plan.End < 10 {
			shortRest = true
		}
		count(v.Planned)
	}
	if shortRest {
		return "rest"
	}
	for _, hours := range weekly {
		if hours > 60 {
			return "hours"
		}
	}
	return "ok"
}

// During publication only the new hours can exceed the limit. During
// a limit reduction all occupied hours have to be checked.
func (s *Schedule) fits(office string, limit int, extra *Interval) bool {
	load := map[int]int{}
	if extra != nil {
		for h := extra.Start; h < extra.End; h++ {
			load[h] = 1
		}
	}
	for _, v := range s.Shifts {
		if !v.committed() || v.Office != office || (extra != nil && !extra.overlaps(v.Planned)) {
			continue
		}
		for h := v.Planned.Start; h < v.Planned.End; h++ {
			load[h]++
			if load[h] > limit {
				return false
			}
		}
	}
	return true
}

func (s *Schedule) Limit(office string, limit int) string {
	o := s.Offices[office]
	if o == nil {
		return "missing"
	}
	if limit < 1 || limit > 1000000 {
		return "invalid"
	}
	if !s.fits(office, limit, nil) {
		return "capacity"
	}
	o.Limit = limit
	return "ok"
}

func (s *Schedule) Publish(id, actor string) string {
	v := s.Shifts[id]
	if v == nil {
		return "missing"
	}
	if v.Status != "offered" {
		return "conflict"
	}
	o, w := s.Offices[v.Office], s.Workers[v.Worker]
	if o.Supervisor != actor {
		return "denied"
	}
	if s.Now > v.Planned.Start {
		return "late"
	}
	if w.Status != "employed" {
		return "conflict"
	}
	if !s.qualified(v) {
		return "credential"
	}
	if s.onLeave(v.Worker, v.Planned) {
		return "absent"
	}
	if code := s.checkWorkload(v); code != "ok" {
		return code
	}
	if !s.fits(v.Office, o.Limit, &v.Planned) {
		return "capacity"
	}
	var flags strings.Builder
	for h := v.Planned.Start; h < v.Planned.End; h++ {
		if o.Holidays[dayOf(h)] {
			flags.WriteByte('1')
		} else {
			flags.WriteByte('0')
		}
	}
	v.Holidays, v.Terms, v.Status = flags.String(), w.Terms, "published"
	return "ok"
}

func (s *Schedule) Load(office string, hour int) (map[string]*Shift, string) {
	if s.Offices[office] == nil {
		return nil, "missing"
	}
	if hour < 1 || hour > lastHour {
		return nil, "invalid"
	}
	result := make(map[string]*Shift)
	for id, v := range s.Shifts {
		if v.Office == office && v.committed() && v.Planned.contains(hour) {
			result[id] = v
		}
	}
	return result, "ok"
}
