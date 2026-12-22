package model

type Calendar map[string]*Shift

func (c Calendar) Peak(office string, window Interval) int {
	load := map[int]int{}
	peak := 0
	for _, s := range c {
		if s.Office != office || !s.Committed() {
			continue
		}
		p := window.Intersect(s.Planned)
		for h := p.Start; h < p.End; h++ {
			load[h]++
			peak = max(peak, load[h])
		}
	}
	return peak
}

// Availability uses scheduled hours even when actual attendance was shorter.
// Check all collisions before reporting a rest or weekly-hours violation.
func (c Calendar) Availability(candidate *Shift) string {
	p := candidate.Planned
	shortRest := false
	first, last := (p.Start-1)/168+1, (p.End-2)/168+1
	totals := [2]int{} // A shift can touch at most two weeks.
	for week := first; week <= last; week++ {
		totals[week-first] = Week(week).Intersect(p).Hours()
	}
	for _, other := range c {
		if other.Worker != candidate.Worker || !other.Committed() {
			continue
		}
		q := other.Planned
		if p.Intersect(q).Hours() > 0 {
			return "overlap"
		}
		if max(p.Start-q.End, q.Start-p.End) < 10 {
			shortRest = true
		}
		for week := first; week <= last; week++ {
			totals[week-first] += Week(week).Intersect(q).Hours()
		}
	}
	if shortRest {
		return "rest"
	}
	if max(totals[0], totals[1]) > 60 {
		return "hours"
	}
	return ""
}

func (c Calendar) PreventsLeave(worker string, p Interval) bool {
	for _, s := range c {
		if s.Worker == worker && s.Committed() && s.Status != "approved" && p.Intersect(s.Planned).Hours() > 0 {
			return true
		}
	}
	return false
}
