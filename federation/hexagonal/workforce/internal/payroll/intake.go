// Package payroll owns independently frozen contributions, calculations,
// approvals and remittances. No live attendance is needed to settle a run.
package payroll

import "strings"

type Attendance interface {
	Identity(worker string) (string, string)
	Approved(shift string) (Record, string)
	Week(worker string, week int) (map[string]Hours, string)
}

type Record struct {
	Worker, Company, Identity  string
	Start, End, Wage, Contract int
	Flags                      string
}

type Hours struct{ Worked, Holiday int }

type Ledger struct {
	Profiles map[string]*Profile
	Runs     map[string]*Run
	Sources  map[string]*Contribution
	Payments map[string]*Remittance
}

func New() *Ledger {
	return &Ledger{
		Profiles: make(map[string]*Profile),
		Runs:     make(map[string]*Run),
		Sources:  make(map[string]*Contribution),
		Payments: make(map[string]*Remittance),
	}
}

type Election struct{ Rate, Allowance int }

func (e Election) valid() bool {
	return e.Rate >= 0 && e.Rate <= 10000 && e.Allowance >= 0 && e.Allowance <= 1000000
}

type Profile struct {
	Worker, Status string
	Election       Election
}

type Run struct {
	Company, Preparer, Status string
	Week                      int
	Slips                     map[string]*Slip
}

type Contribution struct {
	Run, Shift, Identity       string
	Start, End, Wage, Contract int
	Flags, Status              string
}

func (l *Ledger) Enroll(identity, worker string, e Election, attendance Attendance) string {
	if l.Profiles[identity] != nil {
		return "duplicate"
	}
	actual, code := attendance.Identity(worker)
	if code != "ok" {
		return code
	}
	if actual != identity {
		return "mismatch"
	}
	if !e.valid() {
		return "invalid"
	}
	l.Profiles[identity] = &Profile{Worker: worker, Status: "active", Election: e}
	return "ok"
}

func (l *Ledger) Change(identity string, e Election) string {
	p := l.Profiles[identity]
	if p == nil {
		return "missing"
	}
	if p.Status != "active" {
		return "conflict"
	}
	if !e.valid() {
		return "invalid"
	}
	p.Election = e
	return "ok"
}

func (l *Ledger) Block(identity string, blocked bool) string {
	p := l.Profiles[identity]
	if p == nil {
		return "missing"
	}
	if (p.Status == "blocked") == blocked {
		return "conflict"
	}
	p.Status = "active"
	if blocked {
		p.Status = "blocked"
	}
	return "ok"
}

func (l *Ledger) Start(id, company, preparer string, week int) string {
	if l.Runs[id] != nil {
		return "duplicate"
	}
	if week < 1 || week > 5953 {
		return "invalid"
	}
	for _, r := range l.Runs {
		if r.Company == company && r.Week == week && r.Status != "void" {
			return "duplicate"
		}
	}
	l.Runs[id] = &Run{Company: company, Week: week, Preparer: preparer, Status: "collecting"}
	return "ok"
}

func (l *Ledger) Import(id, run, shift string, attendance Attendance) string {
	if l.Sources[id] != nil {
		return "duplicate"
	}
	r := l.Runs[run]
	if r == nil {
		return "missing"
	}
	if r.Status != "collecting" {
		return "conflict"
	}
	for _, c := range l.Sources {
		if c.Run == run && c.Shift == shift && c.Status != "removed" {
			return "duplicate"
		}
	}
	src, code := attendance.Approved(shift)
	if code != "ok" {
		return code
	}
	if src.Company != r.Company {
		return "mismatch"
	}
	start, end := max(src.Start, (r.Week-1)*168+1), min(src.End, r.Week*168+1)
	if start >= end {
		return "outside"
	}
	p := l.Profiles[src.Identity]
	if p == nil {
		return "missing"
	}
	if p.Worker != src.Worker {
		return "mismatch"
	}
	l.Sources[id] = &Contribution{
		Run: run, Shift: shift, Identity: src.Identity, Start: start, End: end,
		Wage: src.Wage, Contract: src.Contract, Flags: src.Flags[start-src.Start : end-src.Start], Status: "included",
	}
	return "ok"
}

func (l *Ledger) Drop(id string) string {
	c := l.Sources[id]
	if c == nil {
		return "missing"
	}
	if c.Status != "included" || l.Runs[c.Run].Status != "collecting" {
		return "conflict"
	}
	c.Status = "removed"
	return "ok"
}

type Comparison struct{ Match, Absent, Unexpected, Different int }

func (l *Ledger) Verify(id, identity string, attendance Attendance) (Comparison, string) {
	var result Comparison
	r := l.Runs[id]
	if r == nil {
		return result, "missing"
	}
	if r.Status != "collecting" {
		return result, "conflict"
	}
	p := l.Profiles[identity]
	if p == nil {
		return result, "missing"
	}
	expected, code := attendance.Week(p.Worker, r.Week)
	if code != "ok" {
		return result, code
	}
	for _, c := range l.Sources {
		if c.Run != id || c.Identity != identity || c.Status != "included" {
			continue
		}
		actual := Hours{Worked: c.End - c.Start, Holiday: strings.Count(c.Flags, "1")}
		if hours, found := expected[c.Shift]; !found {
			result.Unexpected++
		} else if hours != actual {
			result.Different++
		} else {
			result.Match++
		}
	}
	result.Absent = len(expected) - result.Match - result.Different
	return result, "ok"
}
