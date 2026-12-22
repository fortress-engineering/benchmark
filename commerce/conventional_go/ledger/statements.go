package ledger

import (
	"strconv"

	"network/wire"
)

type balance struct {
	Period, Opening, Debit, Credit int
}

func (m balance) closing() int { return m.Opening + m.Debit - m.Credit }

func (b *books) post(l *line) {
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

// Store a snapshot when there is movement. A quiet period carries forward
// the preceding closing, including for groups that later gain descendants.
func (a *account) seal(period int) {
	if a.Current.Debit != 0 || a.Current.Credit != 0 {
		a.Current.Period = period
		a.History = append(a.History, a.Current)
		a.Current = balance{Opening: a.Current.closing()}
	}
}

func (a *account) historical(period int) balance {
	for i := len(a.History) - 1; i >= 0; i-- {
		m := a.History[i]
		if m.Period == period {
			return m
		}
		if m.Period < period {
			return balance{Opening: m.closing()}
		}
	}
	return balance{}
}

func (b *books) trial(c wire.Command) wire.Result {
	a := b.Accounts[c.ID]
	if a == nil {
		return result("missing")
	}
	m := a.Current
	if c.Op == "historical" {
		if c.Day < a.Created || c.Day >= b.Period {
			return result("missing")
		}
		m = a.historical(c.Day)
		if c.Version == 1 {
			return row(c.ID, a.Kind, m.Opening, m.Debit, m.Credit)
		}
	}
	return row(c.ID, a.Kind, m.Opening, m.Debit, m.Credit, m.closing())
}

type statement struct {
	Actor                    string
	Revenue, Expenses, Count int
}

func (b *books) close(c wire.Command) wire.Result {
	if c.Day != b.Period {
		return result("stale")
	}
	if !b.authorized(c.Actor, "audit") {
		return result("forbidden")
	}
	s := statement{Actor: c.Actor}
	involved := false
	for _, j := range b.Journals {
		if j.Status == "draft" || j.Status == "submitted" {
			return result("pending")
		}
		if j.Status == "posted" && j.Period == b.Period {
			s.Count++
			if c.Actor == j.Preparer || c.Actor == j.Approver {
				involved = true
			}
		}
	}
	if involved {
		return result("forbidden")
	}
	for _, a := range b.Accounts {
		// Root groups already include every descendant exactly once.
		if a.Parent == "" {
			switch a.Kind {
			case "income":
				s.Revenue += a.Current.Credit - a.Current.Debit
			case "expense":
				s.Expenses += a.Current.Debit - a.Current.Credit
			}
		}
		a.seal(b.Period)
	}
	b.Statements[b.Period] = s
	b.Period++
	for _, unit := range b.Centers {
		unit.Spent, unit.Limit = 0, 0
	}
	return result("ok")
}

func (b *books) income(period int) wire.Result {
	s, ok := b.Statements[period]
	if !ok {
		return result("missing")
	}
	return row(strconv.Itoa(period), s.Revenue, s.Expenses, s.Revenue-s.Expenses, s.Actor, s.Count)
}
