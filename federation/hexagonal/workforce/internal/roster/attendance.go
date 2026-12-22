package roster

import "strings"

type Signer interface {
	SignAttendance(shift, mandate, unit, supervisor string, worked int) string
}

func (s *Schedule) Enter(id, actor string) string {
	v := s.Shifts[id]
	if v == nil {
		return "missing"
	}
	if v.Status != "published" {
		return "conflict"
	}
	w := s.Workers[v.Worker]
	if w.Identity != actor {
		return "denied"
	}
	if w.Status != "employed" {
		return "conflict"
	}
	if !v.Planned.contains(s.Now) {
		return "outside"
	}
	if !s.qualified(v) {
		return "credential"
	}
	v.Actual.Start, v.Status = s.Now, "working"
	return "ok"
}

func (s *Schedule) Miss(id string) string {
	v := s.Shifts[id]
	if v == nil {
		return "missing"
	}
	if v.Status != "published" {
		return "conflict"
	}
	if s.Now < v.Planned.End {
		return "early"
	}
	v.Status = "absent"
	return "ok"
}

func (s *Schedule) Exit(id, actor string) string {
	v := s.Shifts[id]
	if v == nil {
		return "missing"
	}
	if v.Status != "working" {
		return "conflict"
	}
	if s.Workers[v.Worker].Identity != actor {
		return "denied"
	}
	if s.Now <= v.Actual.Start {
		return "early"
	}
	v.Actual.End, v.Status = min(v.Planned.End, s.Now), "filed"
	return "ok"
}

func (s *Schedule) Amend(id, actor string, start, duration int) string {
	v := s.Shifts[id]
	if v == nil {
		return "missing"
	}
	if v.Status != "filed" {
		return "conflict"
	}
	if s.Workers[v.Worker].Identity != actor {
		return "denied"
	}
	correction := Interval{start, start + duration}
	if duration <= 0 || !correction.within(v.Planned) || correction.End > s.Now {
		return "invalid"
	}
	v.Actual = correction
	return "ok"
}

func (s *Schedule) Approve(id, mandate, actor string, signer Signer) string {
	v := s.Shifts[id]
	if v == nil {
		return "missing"
	}
	if v.Status != "filed" {
		return "conflict"
	}
	o := s.Offices[v.Office]
	if actor != o.Supervisor || actor == s.Workers[v.Worker].Identity {
		return "denied"
	}
	// Signing under the stable shift ID lets the authority reject changed
	// hours even if its first acknowledgment never reached us.
	if code := signer.SignAttendance(id, mandate, o.Unit, actor, v.Actual.duration()); code != "ok" {
		return code
	}
	v.Status = "approved"
	return "ok"
}

type Totals struct{ Worked, Holiday int }

func (v *Shift) flags(period Interval) string {
	return v.Holidays[period.Start-v.Planned.Start : period.End-v.Planned.Start]
}

func (v *Shift) totals(period Interval) Totals {
	return Totals{Worked: period.duration(), Holiday: strings.Count(v.flags(period), "1")}
}

func (v *Shift) Time() Totals {
	if v.Actual.End == 0 {
		return Totals{}
	}
	return v.totals(v.Actual)
}

type Record struct {
	Worker, Office, Unit, Company, Identity string
	Actual                                  Interval
	Terms                                   Terms
	Flags                                   string
}

func (s *Schedule) Record(id string) (Record, string) {
	v := s.Shifts[id]
	if v == nil {
		return Record{}, "missing"
	}
	if v.Status != "approved" {
		return Record{}, "conflict"
	}
	o := s.Offices[v.Office]
	return Record{
		Worker: v.Worker, Office: v.Office, Unit: o.Unit, Company: o.Company,
		Identity: s.Workers[v.Worker].Identity, Actual: v.Actual, Terms: v.Terms, Flags: v.flags(v.Actual),
	}, "ok"
}

func (s *Schedule) Week(worker string, number int) (map[string]Totals, string) {
	if s.Workers[worker] == nil {
		return nil, "missing"
	}
	if number < 1 || number > 5953 {
		return nil, "invalid"
	}
	period := Interval{(number-1)*168 + 1, number*168 + 1}
	result := make(map[string]Totals)
	for id, v := range s.Shifts {
		if v.Worker != worker || v.Status != "approved" || !period.overlaps(v.Actual) {
			continue
		}
		intersection := Interval{max(period.Start, v.Actual.Start), min(period.End, v.Actual.End)}
		result[id] = v.totals(intersection)
	}
	return result, "ok"
}
