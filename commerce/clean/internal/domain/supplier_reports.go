package domain

type Aging struct {
	Current, Days1to30, Days31to60, Older, Disputed int
}

func (a *Aging) Include(i Invoice, allocated, today int) {
	if i.Status == "paid" {
		return
	}
	if i.Status == "disputed" {
		a.Disputed += allocated
	}
	switch age := today - i.Due; {
	case age <= 0:
		a.Current += allocated
	case age <= 30:
		a.Days1to30 += allocated
	case age <= 60:
		a.Days31to60 += allocated
	default:
		a.Older += allocated
	}
}

func (a Aging) Arrears() int { return a.Days1to30 + a.Days31to60 + a.Older }

type Quality struct {
	Stocked, Late, LateUnitDays, Outstanding int
}

func (q *Quality) Include(c Consignment) {
	if c.Status != "stocked" {
		return
	}
	q.Stocked += c.Units
	if c.Late > 0 {
		q.Late += c.Units
		q.LateUnitDays += c.Late * c.Units
	}
}
