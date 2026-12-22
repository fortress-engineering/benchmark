package depot

import "network/application"

type Invoice struct {
	Total, Benefit, Paid, Balance, Recovered, WrittenOff int
}

func (d *Depot) Invoice(id string) (Invoice, application.Status) {
	t := d.Tickets[id]
	if t == nil {
		return Invoice{}, application.Missing
	}
	if t.Agreed == nil {
		return Invoice{}, application.Conflict
	}
	i := Invoice{Total: t.Agreed.Total, Benefit: t.Agreed.Benefit, Paid: t.Paid, Balance: t.Balance()}
	if c := d.Claims[t.Claim]; c != nil && c.Status == "settled" {
		i.Recovered = c.Approved
		i.WrittenOff = i.Benefit - i.Recovered
	}
	return i, application.OK
}

type Report struct {
	Day, Count, Charges, Benefit, Paid, Outstanding, Unsettled, Recovered, WrittenOff int
}

func (d *Depot) Snapshot(id, site string) application.Status {
	if _, ok := d.Reports[id]; ok {
		return application.Duplicate
	}
	r := Report{Day: d.Today}
	for key, t := range d.Tickets {
		if t.Site != site || t.Agreed == nil {
			continue
		}
		i, _ := d.Invoice(key)
		r.Count++
		r.Charges += i.Total
		r.Benefit += i.Benefit
		r.Paid += i.Paid
		r.Outstanding += i.Balance
		r.Recovered += i.Recovered
		r.WrittenOff += i.WrittenOff
	}
	r.Unsettled = r.Benefit - r.Recovered - r.WrittenOff
	d.Reports[id] = r
	return application.OK
}
