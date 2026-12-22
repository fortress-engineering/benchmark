package ledger

import (
	"sort"

	"network/application"
)

type Trial struct{ Opening, Debit, Credit int }

func (t Trial) Closing() int { return t.Opening + t.Debit - t.Credit }

type ClosedTrial struct {
	Period int
	Trial
}

type Income struct {
	Revenue, Expenses int
	Auditor           string
	Count             int
}

// Roll up individual lines, keeping both sides even when an account nets to zero.
func (b *Books) book(l *Line) {
	for id := l.Account; id != ""; {
		a := b.Accounts[id]
		if l.Amount > 0 {
			a.Current.Debit += l.Amount
		} else {
			a.Current.Credit -= l.Amount
		}
		id = a.Parent
	}
}

// Unchanged periods carry forward the last closing amount. The chart is
// append-only, so recording creation dates and movements freezes each trial
// without copying the whole chart on every quiet close.
func (a *Account) seal(day int) {
	if a.Current.Debit != 0 || a.Current.Credit != 0 {
		a.History = append(a.History, ClosedTrial{day, a.Current})
		a.Current = Trial{Opening: a.Current.Closing()}
	}
}

func (b *Books) Historical(id string, day int) (Trial, application.Status) {
	if _, ok := b.Statements[day]; !ok {
		return Trial{}, application.Missing
	}
	a := b.Accounts[id]
	if a == nil || a.Created > day {
		return Trial{}, application.Missing
	}
	i := sort.Search(len(a.History), func(i int) bool { return a.History[i].Period > day })
	if i == 0 {
		return Trial{}, application.OK
	}
	t := a.History[i-1]
	if t.Period == day {
		return t.Trial, application.OK
	}
	return Trial{Opening: t.Closing()}, application.OK
}

func (b *Books) Close(day int, actor string) application.Status {
	if day != b.Period {
		return "stale"
	}
	if !b.authorized(actor, "audit") {
		return application.Forbidden
	}
	statement := Income{Auditor: actor}
	independent := true
	for _, j := range b.Journals {
		if j.Status == "draft" || j.Status == "submitted" {
			return "pending"
		}
		if j.Period == day && j.Status == "posted" {
			statement.Count++
			if actor == j.Preparer || actor == j.Approver {
				independent = false
			}
		}
	}
	if !independent {
		return application.Forbidden
	}
	for _, a := range b.Accounts {
		if a.Parent == "" {
			net := a.Current.Debit - a.Current.Credit
			switch a.Kind {
			case "expense":
				statement.Expenses += net
			case "income":
				statement.Revenue -= net
			}
		}
		a.seal(day)
	}
	for _, c := range b.Centers {
		c.Limit, c.Spent = 0, 0
	}
	b.Statements[day] = statement
	b.Period++
	return application.OK
}
