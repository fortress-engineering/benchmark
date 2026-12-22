// Package payroll orchestrates weekly settlement using independent
// attendance, signing and treasury ports.
package payroll

import "network/group/workforce/internal/payroll/model"

type Attendance struct {
	Worker, Company string
	Work            model.Work
}

type Roster interface {
	Identity(worker string) (identity, err string)
	Record(shift string) (Attendance, string)
	Week(worker string, week int) (map[string]model.Counts, string)
}

type Ledger struct {
	Profiles map[string]*model.Profile
	Runs     map[string]*model.Run
	Sources  map[string]*model.Contribution
	Payments model.Payments
}

func New() *Ledger {
	return &Ledger{Profiles: map[string]*model.Profile{}, Runs: map[string]*model.Run{}, Sources: map[string]*model.Contribution{}, Payments: model.Payments{}}
}

func (l *Ledger) Enroll(id, worker string, e model.Election, r Roster) string {
	if l.Profiles[id] != nil {
		return "duplicate"
	}
	identity, err := r.Identity(worker)
	if err != "" {
		return err
	}
	if identity != id {
		return "mismatch"
	}
	if !e.Valid() {
		return "invalid"
	}
	l.Profiles[id] = &model.Profile{Worker: worker, Status: "active", Election: e}
	return ""
}

func (l *Ledger) Change(id string, e model.Election) string {
	p := l.Profiles[id]
	if p == nil {
		return "missing"
	}
	if p.Status != "active" {
		return "conflict"
	}
	if !e.Valid() {
		return "invalid"
	}
	p.Election = e
	return ""
}

func (l *Ledger) Block(id string, block bool) string {
	p := l.Profiles[id]
	if p == nil {
		return "missing"
	}
	if (p.Status == "blocked") == block {
		return "conflict"
	}
	if block {
		p.Status = "blocked"
	} else {
		p.Status = "active"
	}
	return ""
}

func (l *Ledger) Run(id, company string, week int, preparer string) string {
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
	l.Runs[id] = &model.Run{Company: company, Week: week, Preparer: preparer, Status: "collecting"}
	return ""
}

func (l *Ledger) Import(id, run, shift string, r Roster) string {
	if l.Sources[id] != nil {
		return "duplicate"
	}
	job := l.Runs[run]
	if job == nil {
		return "missing"
	}
	if job.Status != "collecting" {
		return "conflict"
	}
	for _, c := range l.Sources {
		if c.Run == run && c.Shift == shift && c.Status != "removed" {
			return "duplicate"
		}
	}
	a, err := r.Record(shift)
	if err != "" {
		return err
	}
	if a.Company != job.Company {
		return "mismatch"
	}
	work, ok := a.Work.InWeek(job.Week)
	if !ok {
		return "outside"
	}
	p := l.Profiles[work.Identity]
	if p == nil {
		return "missing"
	}
	if p.Worker != a.Worker {
		return "mismatch"
	}
	l.Sources[id] = &model.Contribution{Run: run, Shift: shift, Status: "included", Work: work}
	return ""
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
	return ""
}

type Comparison struct{ Match, Absent, Unexpected, Different int }

func (l *Ledger) Verify(run, identity string, r Roster) (Comparison, string) {
	var result Comparison
	job := l.Runs[run]
	if job == nil {
		return result, "missing"
	}
	if job.Status != "collecting" {
		return result, "conflict"
	}
	p := l.Profiles[identity]
	if p == nil {
		return result, "missing"
	}
	expected, err := r.Week(p.Worker, job.Week)
	if err != "" {
		return result, err
	}
	result.Absent = len(expected)
	for _, c := range l.Sources {
		if c.Run != run || c.Identity != identity || c.Status != "included" {
			continue
		}
		want, ok := expected[c.Shift]
		if !ok {
			result.Unexpected++
			continue
		}
		result.Absent--
		if want == c.Counts() {
			result.Match++
		} else {
			result.Different++
		}
	}
	return result, ""
}
