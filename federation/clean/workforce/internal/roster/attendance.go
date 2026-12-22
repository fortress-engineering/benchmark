package roster

import "network/group/workforce/internal/roster/model"

func (r *Register) Enter(id, actor string) string {
	s := r.Shifts[id]
	if s == nil {
		return "missing"
	}
	if s.Status != "published" {
		return "conflict"
	}
	w := r.Workers[s.Worker]
	if w.Identity != actor {
		return "denied"
	}
	if w.Status != "employed" {
		return "conflict"
	}
	if !s.Planned.Contains(r.Now) {
		return "outside"
	}
	if !r.qualified(s) {
		return "credential"
	}
	s.Actual.Start, s.Status = r.Now, "working"
	return ""
}

func (r *Register) Miss(id string) string {
	s := r.Shifts[id]
	if s == nil {
		return "missing"
	}
	if s.Status != "published" {
		return "conflict"
	}
	if r.Now < s.Planned.End {
		return "early"
	}
	s.Status = "absent"
	return ""
}

func (r *Register) Exit(id, actor string) string {
	s := r.Shifts[id]
	if s == nil {
		return "missing"
	}
	if s.Status != "working" {
		return "conflict"
	}
	if r.Workers[s.Worker].Identity != actor {
		return "denied"
	}
	if r.Now <= s.Actual.Start {
		return "early"
	}
	s.Actual.End, s.Status = min(r.Now, s.Planned.End), "filed"
	return ""
}

func (r *Register) Amend(id, actor string, p model.Interval) string {
	s := r.Shifts[id]
	if s == nil {
		return "missing"
	}
	if s.Status != "filed" {
		return "conflict"
	}
	if r.Workers[s.Worker].Identity != actor {
		return "denied"
	}
	if p.Hours() == 0 || p.Intersect(s.Planned) != p || p.End > r.Now {
		return "invalid"
	}
	s.Actual = p
	return ""
}

func (r *Register) Approve(id, mandate, actor string, charter Charter) string {
	s := r.Shifts[id]
	if s == nil {
		return "missing"
	}
	if s.Status != "filed" {
		return "conflict"
	}
	o := r.Offices[s.Office]
	if o.Supervisor != actor || r.Workers[s.Worker].Identity == actor {
		return "denied"
	}
	// Charter binds the request to this duration even if its reply is lost.
	if err := charter.Sign(id, mandate, o.Unit, actor, s.Actual.Hours()); err != "" {
		return err
	}
	s.Status = "approved"
	return ""
}

func (r *Register) Record(id string) (*model.Shift, *model.Office, string, string) {
	s := r.Shifts[id]
	if s == nil {
		return nil, nil, "", "missing"
	}
	if s.Status != "approved" {
		return nil, nil, "", "conflict"
	}
	return s, r.Offices[s.Office], r.Workers[s.Worker].Identity, ""
}

func (r *Register) Load(office string, hour int) (model.Calendar, string) {
	if r.Offices[office] == nil {
		return nil, "missing"
	}
	if hour < 1 || hour > model.LastHour {
		return nil, "invalid"
	}
	active := model.Calendar{}
	for id, s := range r.Shifts {
		if s.Office == office && s.Committed() && s.Planned.Contains(hour) {
			active[id] = s
		}
	}
	return active, ""
}

func (r *Register) Week(worker string, week int) (map[string]model.Worked, string) {
	if r.Workers[worker] == nil {
		return nil, "missing"
	}
	if week < 1 || week > 5953 {
		return nil, "invalid"
	}
	worked := map[string]model.Worked{}
	for id, s := range r.Shifts {
		if s.Status == "approved" && s.Worker == worker {
			if w := s.WorkedIn(model.Week(week)); w.Hours > 0 {
				worked[id] = w
			}
		}
	}
	return worked, ""
}
