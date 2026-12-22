package workforce

import (
	"fmt"

	"network/wire"
)

// All spans are half-open and measured from the beginning of hour 1.
type span struct{ Start, End int }

func (t span) overlaps(other span) bool {
	return t.Start < other.End && other.Start < t.End
}

func (t span) intersection(other span) span {
	return span{max(t.Start, other.Start), min(t.End, other.End)}
}

func (t span) length() int { return max(0, t.End-t.Start) }

func (r *roster) validSchedule(start, duration, limit int) bool {
	return start >= r.Now && start <= 1000000 && duration >= 1 && duration <= limit && start+duration <= 1000001
}

type leave struct {
	span
	Worker, Status string
}

func (r *roster) onLeave(worker string, period span) bool {
	for _, l := range r.Leaves {
		if l.Worker == worker && l.Status == "granted" && period.overlaps(l.span) {
			return true
		}
	}
	return false
}

func (r *roster) leaveCommand(c wire.Command) wire.Result {
	l := r.Leaves[c.ID]
	if c.Op == "request" {
		if l != nil {
			return result("duplicate")
		}
		w := r.Workers[c.Ref]
		if w == nil {
			return result("missing")
		}
		if w.Status != "employed" {
			return result("conflict")
		}
		if !r.validSchedule(c.Day, c.Units, 720) {
			return result("invalid")
		}
		r.Leaves[c.ID] = &leave{span: span{c.Day, c.Day + c.Units}, Worker: c.Ref, Status: "requested"}
		return result("ok")
	}
	if l == nil {
		return result("missing")
	}
	switch c.Op {
	case "absence":
		return row(c.ID, "%s:%d:%d:%s", l.Worker, l.Start, l.End, l.Status)
	case "withdraw":
		if l.Status != "requested" && l.Status != "granted" {
			return result("conflict")
		}
		if r.Now >= l.Start {
			return result("late")
		}
		l.Status = "withdrawn"
	case "decide":
		if l.Status != "requested" {
			return result("conflict")
		}
		if r.Offices[r.Workers[l.Worker].Office].Supervisor != c.Actor {
			return result("denied")
		}
		switch c.Kind {
		case "refuse":
			l.Status = "refused"
		case "grant":
			if r.onLeave(l.Worker, l.span) {
				return result("overlap")
			}
			for _, s := range r.Shifts {
				if s.Worker == l.Worker && s.overlaps(l.span) {
					switch s.Status {
					case "published", "working", "filed":
						return result("overlap")
					}
				}
			}
			l.Status = "granted"
		default:
			return result("invalid")
		}
	}
	return result("ok")
}

type shift struct {
	span
	Office, Activity, Worker, Status string
	Wage, Hours                      int
	Flags                            string
	Actual                           span
}

func (s *shift) committed() bool {
	switch s.Status {
	case "published", "working", "filed", "approved":
		return true
	}
	return false
}

func (r *roster) qualified(s *shift) bool {
	for _, cert := range r.Certificates {
		if cert.Worker == s.Worker && cert.Activity == s.Activity && cert.Status == "current" && cert.Through >= calendarDay(s.End-1) {
			return true
		}
	}
	return false
}

func (r *roster) schedule(c wire.Command) wire.Result {
	s := r.Shifts[c.ID]
	if c.Op == "shift" {
		if s != nil {
			return result("duplicate")
		}
		if r.Offices[c.Ref] == nil {
			return result("missing")
		}
		if !r.validSchedule(c.Day, c.Units, 12) {
			return result("invalid")
		}
		r.Shifts[c.ID] = &shift{span: span{c.Day, c.Day + c.Units}, Office: c.Ref, Activity: c.Kind, Status: "open"}
		return result("ok")
	}
	if s == nil {
		return result("missing")
	}
	switch c.Op {
	case "offer":
		if s.Status != "open" {
			return result("conflict")
		}
		w := r.Workers[c.Ref]
		if w == nil {
			return result("missing")
		}
		if w.Status != "employed" {
			return result("conflict")
		}
		if r.Offices[w.Office].Company != r.Offices[s.Office].Company {
			return result("mismatch")
		}
		if r.Now > s.Start {
			return result("late")
		}
		s.Worker, s.Status = c.Ref, "offered"
	case "retract":
		if s.Status != "offered" {
			return result("conflict")
		}
		s.Worker, s.Status = "", "open"
	case "publish":
		return r.publish(s, c.Actor)
	case "cancel":
		if s.Status != "open" && s.Status != "offered" && s.Status != "published" {
			return result("conflict")
		}
		if r.Now > s.Start {
			return result("late")
		}
		s.Status = "cancelled"
	case "duty":
		worker := s.Worker
		if worker == "" {
			worker = "-"
		}
		duty := fmt.Sprintf("%s:%s:%d:%d:%s:%s", s.Office, s.Activity, s.Start, s.End, worker, s.Status)
		if c.Version != 1 {
			duty += fmt.Sprintf(":%d:%d", s.Wage, s.Hours)
		}
		return rows(map[string]string{c.ID: duty})
	}
	return result("ok")
}

func (r *roster) publish(s *shift, actor string) wire.Result {
	if s.Status != "offered" {
		return result("conflict")
	}
	office := r.Offices[s.Office]
	if office.Supervisor != actor {
		return result("denied")
	}
	if r.Now > s.Start {
		return result("late")
	}
	w := r.Workers[s.Worker]
	if w.Status != "employed" {
		return result("conflict")
	}
	if !r.qualified(s) {
		return result("credential")
	}
	if r.onLeave(s.Worker, s.span) {
		return result("absent")
	}
	if code := r.checkCommitments(s, office.Limit); code != "ok" {
		return result(code)
	}

	flags := make([]byte, s.length())
	for i := range flags {
		flags[i] = '0'
		if office.Holidays[calendarDay(s.Start+i)] {
			flags[i] = '1'
		}
	}
	s.Flags = string(flags)
	s.Wage, s.Hours = w.Wage, w.Hours
	s.Status = "published"
	return result("ok")
}

func weekSpan(number int) span {
	start := 1 + (number-1)*168
	return span{start, start + 168}
}

// Accumulate lower-priority violations so map iteration cannot put a rest
// or capacity error ahead of an overlap. Only weeks touched by s can change.
func (r *roster) checkCommitments(s *shift, limit int) string {
	first := weekSpan(1 + (s.Start-1)/168)
	next := weekSpan(2 + (s.Start-1)/168)
	firstHours, nextHours := s.intersection(first).length(), s.intersection(next).length()
	occupied := make([]int, s.length())
	shortRest := false
	for _, other := range r.Shifts {
		if !other.committed() {
			continue
		}
		if s.Worker == other.Worker {
			if s.overlaps(other.span) {
				return "overlap"
			}
			if max(s.Start-other.End, other.Start-s.End) < 10 {
				shortRest = true
			}
			firstHours += other.intersection(first).length()
			if s.End > first.End {
				nextHours += other.intersection(next).length()
			}
		}
		if s.Office == other.Office {
			shared := s.intersection(other.span)
			for h := shared.Start; h < shared.End; h++ {
				occupied[h-s.Start]++
			}
		}
	}
	if shortRest {
		return "rest"
	}
	if firstHours > 60 || nextHours > 60 {
		return "hours"
	}
	for _, count := range occupied {
		if count >= limit {
			return "capacity"
		}
	}
	return "ok"
}
