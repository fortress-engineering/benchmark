package sales

import "network/application"

type Aging struct {
	NotDue, Days1to30, Days31to60, Older int
}

func (a Aging) PastDue() int { return a.Days1to30 + a.Days31to60 + a.Older }

func (o *Office) Age(buyer string) Aging {
	var a Aging
	for _, i := range o.Invoices {
		if i.Buyer != buyer || i.Status != "open" {
			continue
		}
		days := o.Today - i.Due
		switch {
		case days <= 0:
			a.NotDue += i.outstanding()
		case days <= 30:
			a.Days1to30 += i.outstanding()
		case days <= 60:
			a.Days31to60 += i.outstanding()
		default:
			a.Older += i.outstanding()
		}
	}
	return a
}

type Statement struct {
	Buyer                                         string
	Day, Exposure, PastDue, RealizedFX, Unapplied int
}

func (o *Office) Statement(id, buyer string) application.Status {
	if o.Statements[id] != nil {
		return application.Duplicate
	}
	b := o.Buyers[buyer]
	if b == nil {
		return application.Missing
	}
	s := &Statement{Buyer: buyer, Day: o.Today, Exposure: b.Exposure, PastDue: o.Age(buyer).PastDue(), RealizedFX: b.RealizedFX}
	for _, r := range o.Receipts {
		if r.Buyer == buyer {
			s.Unapplied += r.Unapplied
		}
	}
	o.Statements[id] = s
	return application.OK
}
