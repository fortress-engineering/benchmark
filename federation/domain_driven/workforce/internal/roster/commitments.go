package roster

const lastHour = 1000000

func dateOf(hour int) int         { return 1 + (hour-1)/24 }
func weekOf(hour int) int         { return 1 + (hour-1)/168 }
func weekRange(week int) interval { return interval{1 + (week-1)*168, 1 + week*168} }

type interval struct{ Start, End int }

func (i interval) length() int              { return i.End - i.Start }
func (i interval) contains(h int) bool      { return i.Start <= h && h < i.End }
func (i interval) overlaps(j interval) bool { return i.Start < j.End && j.Start < i.End }
func (i interval) clip(j interval) interval {
	if !i.overlaps(j) {
		return interval{}
	}
	return interval{max(i.Start, j.Start), min(i.End, j.End)}
}
func (i interval) available(now, limit int) bool {
	return i.Start >= now && i.length() >= 1 && i.length() <= limit && i.End <= lastHour+1
}

type leave struct {
	Worker, Status string
	Period         interval
}

func (s *schedule) request(id, person string, period interval) string {
	if s.Leaves[id] != nil {
		return "duplicate"
	}
	w := s.Workers[person]
	if w == nil {
		return "missing"
	}
	if w.Status != "employed" {
		return "conflict"
	}
	if !period.available(s.Now, 720) {
		return "invalid"
	}
	s.Leaves[id] = &leave{Worker: person, Period: period, Status: "requested"}
	return ""
}

func (s *schedule) away(person string, period interval) bool {
	for _, l := range s.Leaves {
		if l.Worker == person && l.Status == "granted" && period.overlaps(l.Period) {
			return true
		}
	}
	return false
}

func (s *schedule) decide(id, actor, decision string) string {
	l := s.Leaves[id]
	if l == nil {
		return "missing"
	}
	if l.Status != "requested" {
		return "conflict"
	}
	if s.Offices[s.Workers[l.Worker].Office].Supervisor != actor {
		return "denied"
	}
	switch decision {
	case "refuse":
		l.Status = "refused"
	case "grant":
		if s.away(l.Worker, l.Period) {
			return "overlap"
		}
		for _, d := range s.Shifts {
			if d.Worker == l.Worker && d.committed() && d.Status != "approved" && d.Planned.overlaps(l.Period) {
				return "overlap"
			}
		}
		l.Status = "granted"
	default:
		return "invalid"
	}
	return ""
}

func (l *leave) withdraw(now int) string {
	if l == nil {
		return "missing"
	}
	if l.Status != "requested" && l.Status != "granted" {
		return "conflict"
	}
	if now >= l.Period.Start {
		return "late"
	}
	l.Status = "withdrawn"
	return ""
}

type shift struct {
	Office, Activity, Worker, Status string
	Planned, Actual                  interval
	Frozen                           terms
	HolidayFlags                     string
}

func (d *shift) committed() bool {
	switch d.Status {
	case "published", "working", "filed", "approved":
		return true
	}
	return false
}

func (s *schedule) vacancy(id, office, activity string, period interval) string {
	if s.Shifts[id] != nil {
		return "duplicate"
	}
	if s.Offices[office] == nil {
		return "missing"
	}
	if !period.available(s.Now, 12) {
		return "invalid"
	}
	s.Shifts[id] = &shift{Office: office, Activity: activity, Planned: period, Status: "open"}
	return ""
}

func (s *schedule) offer(id, person string) string {
	d := s.Shifts[id]
	if d == nil {
		return "missing"
	}
	if d.Status != "open" {
		return "conflict"
	}
	w := s.Workers[person]
	if w == nil {
		return "missing"
	}
	if w.Status != "employed" {
		return "conflict"
	}
	if s.Offices[w.Office].Company != s.Offices[d.Office].Company {
		return "mismatch"
	}
	if s.Now > d.Planned.Start {
		return "late"
	}
	d.Worker, d.Status = person, "offered"
	return ""
}

func (d *shift) retract() string {
	if d == nil {
		return "missing"
	}
	if d.Status != "offered" {
		return "conflict"
	}
	d.Worker, d.Status = "", "open"
	return ""
}

func (d *shift) cancel(now int) string {
	if d == nil {
		return "missing"
	}
	switch d.Status {
	case "open", "offered", "published":
	default:
		return "conflict"
	}
	if now > d.Planned.Start {
		return "late"
	}
	d.Status = "cancelled"
	return ""
}

// peak counts scheduled hours, including the candidate when testing publication.
// Every shift spans at most twelve hours, even on a very sparse calendar.
func (s *schedule) peak(office string, candidate interval) int {
	loads := map[int]int{}
	peak := 0
	count := func(period interval) {
		for h := period.Start; h < period.End; h++ {
			loads[h]++
			peak = max(peak, loads[h])
		}
	}
	count(candidate)
	for _, d := range s.Shifts {
		if d.Office == office && d.committed() {
			count(d.Planned)
		}
	}
	return peak
}

func (s *schedule) checkWorkload(person string, proposed interval) string {
	// Defer rest and hours failures until all overlaps have been ruled out.
	rested := true
	weekly := map[int]int{}
	for h := proposed.Start; h < proposed.End; h++ {
		weekly[weekOf(h)]++
	}
	for _, d := range s.Shifts {
		if d.Worker != person || !d.committed() {
			continue
		}
		prior := d.Planned
		if prior.overlaps(proposed) {
			return "overlap"
		}
		if max(proposed.Start-prior.End, prior.Start-proposed.End) < 10 {
			rested = false
		}
		for week := range weekly {
			weekly[week] += prior.clip(weekRange(week)).length()
		}
	}
	if !rested {
		return "rest"
	}
	for _, hours := range weekly {
		if hours > 60 {
			return "hours"
		}
	}
	return ""
}

func (s *schedule) publish(id, actor string) string {
	d := s.Shifts[id]
	if d == nil {
		return "missing"
	}
	if d.Status != "offered" {
		return "conflict"
	}
	o, w := s.Offices[d.Office], s.Workers[d.Worker]
	if o.Supervisor != actor {
		return "denied"
	}
	if s.Now > d.Planned.Start {
		return "late"
	}
	if w.Status != "employed" {
		return "conflict"
	}
	if !s.qualified(d) {
		return "credential"
	}
	if s.away(d.Worker, d.Planned) {
		return "absent"
	}
	if code := s.checkWorkload(d.Worker, d.Planned); code != "" {
		return code
	}
	if s.peak(d.Office, d.Planned) > o.Capacity {
		return "capacity"
	}
	d.publish(w.Terms, o.Holidays)
	return ""
}

func (d *shift) publish(t terms, holidays map[int]bool) {
	flags := make([]byte, d.Planned.length())
	for i := range flags {
		flags[i] = '0'
		if holidays[dateOf(d.Planned.Start+i)] {
			flags[i] = '1'
		}
	}
	d.Frozen, d.HolidayFlags, d.Status = t, string(flags), "published"
}
