package supply

type Aging struct {
	Current, Days1to30, Days31to60, Older, Disputed int
}

func (a Aging) Arrears() int { return a.Days1to30 + a.Days31to60 + a.Older }

// A ranking needs only the overdue flag, once per vendor across all bids.
func (o *Office) overdueVendors() map[string]bool {
	overdue := make(map[string]bool)
	for _, b := range o.Invoices {
		if b.Status != "paid" && b.Due < o.Today {
			c := o.Consignments[b.Consignment]
			overdue[o.Purchases[c.Purchase].Vendor] = true
		}
	}
	return overdue
}

func (o *Office) Aging(vendor string) Aging {
	var a Aging
	for _, b := range o.Invoices {
		if b.Status == "paid" {
			continue
		}
		c := o.Consignments[b.Consignment]
		if o.Purchases[c.Purchase].Vendor != vendor {
			continue
		}
		age := o.Today - b.Due
		switch {
		case age <= 0:
			a.Current += c.Gross
		case age <= 30:
			a.Days1to30 += c.Gross
		case age <= 60:
			a.Days31to60 += c.Gross
		default:
			a.Older += c.Gross
		}
		if b.Status == "disputed" {
			a.Disputed += c.Gross
		}
	}
	return a
}
