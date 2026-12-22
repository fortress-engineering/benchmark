package roster

import "strings"

func (s *schedule) enter(id, identity string) string {
	d := s.Shifts[id]
	if d == nil {
		return "missing"
	}
	if d.Status != "published" {
		return "conflict"
	}
	w := s.Workers[d.Worker]
	if w.Identity != identity {
		return "denied"
	}
	if w.Status != "employed" {
		return "conflict"
	}
	if !d.Planned.contains(s.Now) {
		return "outside"
	}
	if !s.qualified(d) {
		return "credential"
	}
	d.Actual.Start, d.Status = s.Now, "working"
	return ""
}

func (d *shift) miss(now int) string {
	if d == nil {
		return "missing"
	}
	if d.Status != "published" {
		return "conflict"
	}
	if now < d.Planned.End {
		return "early"
	}
	d.Status = "absent"
	return ""
}

func (s *schedule) exit(id, identity string) string {
	d := s.Shifts[id]
	if d == nil {
		return "missing"
	}
	if d.Status != "working" {
		return "conflict"
	}
	if s.Workers[d.Worker].Identity != identity {
		return "denied"
	}
	if s.Now <= d.Actual.Start {
		return "early"
	}
	d.Actual.End, d.Status = min(s.Now, d.Planned.End), "filed"
	return ""
}

func (s *schedule) amend(id, identity string, actual interval) string {
	d := s.Shifts[id]
	if d == nil {
		return "missing"
	}
	if d.Status != "filed" {
		return "conflict"
	}
	if s.Workers[d.Worker].Identity != identity {
		return "denied"
	}
	if actual.length() < 1 || actual.Start < d.Planned.Start || actual.End > min(d.Planned.End, s.Now) {
		return "invalid"
	}
	d.Actual = actual
	return ""
}

type endorsement struct {
	Shift, Mandate, Unit, Supervisor string
	Hours                            int
}

func (s *schedule) approve(id, mandate, actor string, sign func(endorsement) string) string {
	d := s.Shifts[id]
	if d == nil {
		return "missing"
	}
	if d.Status != "filed" {
		return "conflict"
	}
	o := s.Offices[d.Office]
	if actor != o.Supervisor || actor == s.Workers[d.Worker].Identity {
		return "denied"
	}
	request := endorsement{id, mandate, o.Unit, actor, d.Actual.length()}
	if code := sign(request); code != "" {
		return code
	}
	d.Status = "approved"
	return ""
}

func (d *shift) flags(work interval) string {
	if work.End == 0 {
		return ""
	}
	return d.HolidayFlags[work.Start-d.Planned.Start : work.End-d.Planned.Start]
}

func (d *shift) hours(work interval) (int, int) {
	flags := d.flags(work)
	return len(flags), strings.Count(flags, "1")
}
