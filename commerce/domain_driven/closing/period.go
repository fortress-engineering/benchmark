// Package closing keeps gross trial activity and immutable financial periods.
package closing

import (
	"network/accounting"
	"network/decision"
	"network/journals"
)

type Trial struct{ Opening, Debit, Credit int }

func (t Trial) Closing() int { return t.Opening + t.Debit - t.Credit }

type Period struct {
	Activity                 map[string]Trial
	Revenue, Expenses, Count int
	Auditor                  string
}

type Books struct {
	Current int
	Periods map[int]*Period
}

func newPeriod() *Period { return &Period{Activity: map[string]Trial{}} }
func New() Books         { return Books{Current: 1, Periods: map[int]*Period{1: newPeriod()}} }

// Sparse snapshots carry forward the latest closing balance when there
// was no activity. Chart membership is determined by the opening period.
func (b Books) Trial(id string, day int) Trial {
	for p := day; p >= 1; p-- {
		if t, ok := b.Periods[p].Activity[id]; ok {
			if p == day {
				return t
			}
			return Trial{Opening: t.Closing()}
		}
	}
	return Trial{}
}

func (b Books) Post(j *journals.Journal, chart accounting.Chart) {
	p := b.Periods[b.Current]
	p.Count++
	for _, l := range j.Lines {
		if l.Status != "active" {
			continue
		}
		switch chart[l.Account].Kind {
		case "income":
			p.Revenue -= l.Amount
		case "expense":
			p.Expenses += l.Amount
		}
		for id := l.Account; id != ""; id = chart[id].Parent {
			t := b.Trial(id, b.Current)
			if l.Amount > 0 {
				t.Debit += l.Amount
			} else {
				t.Credit -= l.Amount
			}
			p.Activity[id] = t
		}
	}
}

func (b *Books) Close(day int, actor string, grants accounting.Mandates, register journals.Register) decision.Code {
	if day != b.Current {
		return "stale"
	}
	if !grants.Allows(actor, "audit", day) {
		return decision.Forbidden
	}
	involved := false
	for _, j := range register.Entries {
		if j.Period != day {
			continue
		}
		switch j.Status {
		case "draft", "submitted":
			return "pending"
		case "posted":
			if j.Preparer == actor || j.Approver == actor {
				involved = true
			}
		}
	}
	if involved {
		return decision.Forbidden
	}
	b.Periods[day].Auditor = actor
	b.Current++
	b.Periods[b.Current] = newPeriod()
	return decision.OK
}
