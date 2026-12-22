package domain

import "sort"

type Trial struct {
	Kind                           string
	Period, Opening, Debit, Credit int
}

func (t Trial) Closing() int { return t.Opening + t.Debit - t.Credit }

// Only periods with movement need a stored row. Creation dates and
// immutable classifications distinguish idle accounts from absent ones.
func (a *Account) TrialFor(period int) Trial {
	i := sort.Search(len(a.Activity), func(i int) bool { return a.Activity[i].Period >= period })
	if i < len(a.Activity) && a.Activity[i].Period == period {
		return a.Activity[i]
	}
	result := Trial{Kind: a.Kind, Period: period}
	if i > 0 {
		result.Opening = a.Activity[i-1].Closing()
	}
	return result
}

func (a *Account) post(period, amount int) {
	n := len(a.Activity)
	if n == 0 || a.Activity[n-1].Period != period {
		a.Activity = append(a.Activity, a.TrialFor(period))
	}
	current := &a.Activity[len(a.Activity)-1]
	if amount > 0 {
		current.Debit += amount
	} else {
		current.Credit -= amount
	}
}

type Income struct {
	Revenue, Expenses, Count int
	Auditor                  string
}

func (j *Journal) Approve(actor string, grants Mandates, center *Center, chart Chart, income *Income) Fault {
	if j.Status != "submitted" {
		return Conflict
	}
	if !grants.Allows(actor, "approve", j.Period) || actor == j.Preparer || actor == center.Manager {
		return Forbidden
	}
	expense, revenue := 0, 0
	for account, amount := range j.Preview() {
		a := chart[account]
		if a.Frozen {
			return "frozen"
		}
		switch a.Kind {
		case "expense":
			expense += amount
		case "income":
			revenue -= amount
		}
	}
	if center.Spent+expense > center.Limit {
		return "budget"
	}
	// Gross activity must include opposing lines even when the net is zero.
	for _, l := range j.Lines {
		if l.Status != "active" {
			continue
		}
		for a := chart[l.Account]; a != nil; a = chart[a.Parent] {
			a.post(j.Period, l.Amount)
		}
	}
	center.Spent += expense
	income.Expenses += expense
	income.Revenue += revenue
	income.Count++
	j.Status, j.Approver = "posted", actor
	return ""
}
