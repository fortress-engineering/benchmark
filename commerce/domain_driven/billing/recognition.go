package billing

import "network/decision"

type Earnings struct {
	Flat, Variable, Tax, Credit int
}

func (e Earnings) Net() int { return e.Flat + e.Variable - e.Credit }

func (i *Invoice) Earned(day, today int) (Earnings, decision.Code) {
	if i == nil {
		return Earnings{}, decision.Missing
	}
	if day < 1 || day > today {
		return Earnings{}, decision.Invalid
	}
	if day < i.Start {
		return Earnings{}, decision.OK
	}
	if day >= i.End {
		return Earnings{Flat: i.Price.Flat, Variable: i.Price.Variable, Tax: i.Price.Tax, Credit: i.Credit}, decision.OK
	}
	// Round only after accumulating elapsed service days. Reprice the
	// corrected meter through the cut with the original included allowance.
	flat := i.Price.Flat * (day - i.Start + 1) / (i.End - i.Start + 1)
	return Earnings{Flat: flat, Variable: i.VariableThrough(day)}, decision.OK
}

type Report struct {
	Owner                                                         string
	Day, Cycles, Gross, Credit, Paid, PendingCash, Exported, Owed int
}

func (a Accounts) SealBook(id, owner string, today int) decision.Code {
	if _, ok := a.Reports[id]; ok {
		return decision.Duplicate
	}
	r := Report{Owner: owner, Day: today}
	for _, i := range a.Invoices {
		if i.Owner != owner {
			continue
		}
		r.Cycles++
		r.Gross += i.Price.Total
		r.Credit += i.Credit
		r.Paid += i.Paid
		r.Owed += i.Balance()
		if i.Exported {
			r.Exported += i.Paid
		} else {
			r.PendingCash += i.Paid
		}
	}
	a.Reports[id] = r
	return decision.OK
}
