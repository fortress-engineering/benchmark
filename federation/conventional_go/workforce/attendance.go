package workforce

import (
	"fmt"
	"strings"

	"network/wire"
)

func (r *roster) attendance(c wire.Command, call wire.Call) wire.Result {
	s := r.Shifts[c.ID]
	if s == nil {
		return result("missing")
	}
	w, o := r.Workers[s.Worker], r.Offices[s.Office]
	switch c.Op {
	case "enter":
		if s.Status != "published" {
			return result("conflict")
		}
		if w.Identity != c.Actor {
			return result("denied")
		}
		if w.Status != "employed" {
			return result("conflict")
		}
		if r.Now < s.Start || r.Now >= s.End {
			return result("outside")
		}
		if !r.qualified(s) {
			return result("credential")
		}
		s.Actual.Start, s.Status = r.Now, "working"
	case "miss":
		if s.Status != "published" {
			return result("conflict")
		}
		if r.Now < s.End {
			return result("early")
		}
		s.Status = "absent"
	case "exit":
		if s.Status != "working" {
			return result("conflict")
		}
		if w.Identity != c.Actor {
			return result("denied")
		}
		if r.Now <= s.Actual.Start {
			return result("early")
		}
		s.Actual.End, s.Status = min(r.Now, s.End), "filed"
	case "amend":
		if s.Status != "filed" {
			return result("conflict")
		}
		if w.Identity != c.Actor {
			return result("denied")
		}
		if c.Day < s.Start || c.Day >= s.End || c.Units < 1 || c.Units > min(s.End, r.Now)-c.Day {
			return result("invalid")
		}
		s.Actual = span{c.Day, c.Day + c.Units}
	case "approve":
		if s.Status != "filed" {
			return result("conflict")
		}
		if c.Actor != o.Supervisor || c.Actor == w.Identity {
			return result("denied")
		}
		// Charter binds the duration to the shift ID even across a lost reply.
		sign := wire.Command{Op: "sign", ID: c.ID, Ref: c.Ref, Site: o.Unit, Actor: c.Actor, Key: "roster", Kind: "employ", Amount: s.Actual.length()}
		reply := contact(call, "charter", sign)
		if reply.Code != "ok" {
			return reply
		}
		s.Status = "approved"
	case "time":
		return row(c.ID, "%d:%d:%d:%d", s.Actual.Start, s.Actual.End, s.Actual.length(), s.holidays(s.Actual))
	case "record":
		if s.Status != "approved" {
			return result("conflict")
		}
		record := fmt.Sprintf("%s:%s:%s:%s:%s:%d:%d:%d:%d", s.Worker, s.Office, o.Unit, o.Company, w.Identity, s.Actual.Start, s.Actual.End, s.Wage, s.Hours)
		if c.Version != 1 {
			record += ":" + s.flagsFor(s.Actual)
		}
		return rows(map[string]string{c.ID: record})
	}
	return result("ok")
}

func (s *shift) flagsFor(t span) string {
	if t.length() == 0 {
		return ""
	}
	return s.Flags[t.Start-s.Start : t.End-s.Start]
}

func (s *shift) holidays(t span) int { return strings.Count(s.flagsFor(t), "1") }

func (r *roster) week(worker string, number int) wire.Result {
	if number < 1 || number > 5953 {
		return result("invalid")
	}
	week := weekSpan(number)
	values := map[string]string{}
	for id, s := range r.Shifts {
		if s.Status != "approved" || s.Worker != worker {
			continue
		}
		t := s.Actual.intersection(week)
		if t.length() > 0 {
			values[id] = fmt.Sprintf("%d:%d", t.length(), s.holidays(t))
		}
	}
	return rows(values)
}
