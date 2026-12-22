package receivables

import "network/decision"

type Aging struct{ Current, FirstMonth, SecondMonth, Older int }

func (a Aging) PastDue() int { return a.FirstMonth + a.SecondMonth + a.Older }
func (l Ledger) Age(buyer string, today int) Aging {
	var a Aging
	for _, i := range l.Invoices {
		if i.Buyer != buyer || i.Status != "open" {
			continue
		}
		unpaid, late := i.Base-i.PaidBase, today-i.Due
		switch {
		case late <= 0:
			a.Current += unpaid
		case late <= 30:
			a.FirstMonth += unpaid
		case late <= 60:
			a.SecondMonth += unpaid
		default:
			a.Older += unpaid
		}
	}
	return a
}

type Promise struct {
	Invoice, Actor, Status string
	Day, Principal         int
}

func (l Ledger) Chase(id, invoice, actor string, day, today int) decision.Code {
	if l.Cases[id] != nil {
		return decision.Duplicate
	}
	i := l.Invoices[invoice]
	if i == nil {
		return decision.Missing
	}
	if i.Status != "open" || today <= i.Due {
		return "notdue"
	}
	if day <= today {
		return decision.Invalid
	}
	for _, p := range l.Cases {
		if p.Invoice == invoice && p.Status == "promised" {
			return decision.Duplicate
		}
	}
	l.Cases[id] = &Promise{invoice, actor, "promised", day, i.Base - i.PaidBase}
	return decision.OK
}
func (l Ledger) Review(id string, today int) decision.Code {
	p := l.Cases[id]
	if p == nil {
		return decision.Missing
	}
	if p.Status != "promised" {
		return decision.Conflict
	}
	i := l.Invoices[p.Invoice]
	switch {
	case i.Status == "paid":
		p.Status = "resolved"
	case today > p.Day:
		p.Status = "broken"
		l.Buyers[i.Buyer].Status = "blocked"
	default:
		return "early"
	}
	return decision.OK
}
