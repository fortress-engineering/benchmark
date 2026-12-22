package roster

const lastHour = 1000000

type Interval struct{ Start, End int }

func (i Interval) duration() int                { return i.End - i.Start }
func (i Interval) contains(h int) bool          { return i.Start <= h && h < i.End }
func (i Interval) overlaps(other Interval) bool { return i.Start < other.End && other.Start < i.End }
func (i Interval) within(other Interval) bool   { return i.Start >= other.Start && i.End <= other.End }
func (i Interval) valid(now, limit int) bool {
	return i.Start >= now && i.duration() > 0 && i.duration() <= limit && i.End <= lastHour+1
}

func dayOf(h int) int  { return (h-1)/24 + 1 }
func weekOf(h int) int { return (h-1)/168 + 1 }

type Leave struct {
	Worker string
	Period Interval
	Status string
}

func (s *Schedule) Request(id, worker string, start, duration int) string {
	if s.Leaves[id] != nil {
		return "duplicate"
	}
	w := s.Workers[worker]
	if w == nil {
		return "missing"
	}
	if w.Status != "employed" {
		return "conflict"
	}
	period := Interval{start, start + duration}
	if !period.valid(s.Now, 720) {
		return "invalid"
	}
	s.Leaves[id] = &Leave{Worker: worker, Period: period, Status: "requested"}
	return "ok"
}

func (s *Schedule) onLeave(worker string, period Interval) bool {
	for _, l := range s.Leaves {
		if l.Worker == worker && l.Status == "granted" && period.overlaps(l.Period) {
			return true
		}
	}
	return false
}

func (s *Schedule) Decide(id, actor, decision string) string {
	l := s.Leaves[id]
	if l == nil {
		return "missing"
	}
	if l.Status != "requested" {
		return "conflict"
	}
	if actor != s.Offices[s.Workers[l.Worker].Office].Supervisor {
		return "denied"
	}
	switch decision {
	case "refuse":
		l.Status = "refused"
	case "grant":
		if s.onLeave(l.Worker, l.Period) {
			return "overlap"
		}
		for _, v := range s.Shifts {
			if v.Worker != l.Worker || !v.Planned.overlaps(l.Period) {
				continue
			}
			switch v.Status {
			case "published", "working", "filed":
				return "overlap"
			}
		}
		l.Status = "granted"
	default:
		return "invalid"
	}
	return "ok"
}

func (s *Schedule) Withdraw(id string) string {
	l := s.Leaves[id]
	if l == nil {
		return "missing"
	}
	if l.Status != "requested" && l.Status != "granted" {
		return "conflict"
	}
	if s.Now >= l.Period.Start {
		return "late"
	}
	l.Status = "withdrawn"
	return "ok"
}
