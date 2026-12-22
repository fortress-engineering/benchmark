// Package model describes roster commitments in absolute, half-open hours.
package model

const LastHour = 1000000

func Day(hour int) int     { return 1 + (hour-1)/24 }
func Week(n int) Interval  { return Interval{(n-1)*168 + 1, n*168 + 1} }
func ValidDate(n int) bool { return n >= 1 && n <= 365000 }

type Interval struct{ Start, End int }

func (i Interval) Hours() int { return max(0, i.End-i.Start) }
func (i Interval) Intersect(j Interval) Interval {
	return Interval{max(i.Start, j.Start), min(i.End, j.End)}
}
func (i Interval) Contains(h int) bool { return i.Start <= h && h < i.End }
func (i Interval) Valid(now, limit int) bool {
	return i.Start >= now && i.End <= LastHour+1 && i.Hours() > 0 && i.Hours() <= limit
}

type Office struct {
	Unit, Company, Supervisor string
	Limit                     int
	Holidays                  map[int]bool
}
type Terms struct{ Wage, Hours int }

func (t Terms) Valid() bool { return t.Wage >= 1 && t.Wage <= 1000000 && t.Hours >= 1 && t.Hours <= 48 }

type Worker struct {
	Office, Identity, Status string
	Terms
}
type Certificate struct {
	Worker, Activity string
	Through          int
	Status           string
}
type Leave struct {
	Worker string
	Period Interval
	Status string
}
type Shift struct {
	Office, Activity, Worker, Status string
	Planned, Actual                  Interval
	Terms
	Flags string
}

func (s Shift) Committed() bool {
	switch s.Status {
	case "published", "working", "filed", "approved":
		return true
	}
	return false
}

func (s *Shift) Publish(terms Terms, holidays map[int]bool) {
	s.Terms = terms
	for h := s.Planned.Start; h < s.Planned.End; h++ {
		if holidays[Day(h)] {
			s.Flags += "1"
		} else {
			s.Flags += "0"
		}
	}
	s.Status = "published"
}

func (s Shift) WorkedFlags() string {
	if s.Actual.Hours() == 0 {
		return ""
	}
	return s.Flags[s.Actual.Start-s.Planned.Start : s.Actual.End-s.Planned.Start]
}

type Worked struct{ Hours, Holidays int }

func (s Shift) WorkedIn(window Interval) Worked {
	p := window.Intersect(s.Actual)
	w := Worked{Hours: p.Hours()}
	for h := p.Start; h < p.End; h++ {
		if s.Flags[h-s.Planned.Start] == '1' {
			w.Holidays++
		}
	}
	return w
}
