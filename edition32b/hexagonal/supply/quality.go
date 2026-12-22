package supply

type Quality struct {
	Stocked, Late, LateUnitDays, Outstanding int
}

func (o *Office) Quality(vendor string) Quality {
	var q Quality
	for _, p := range o.Purchases {
		if p.Vendor == vendor && p.Status != "terminated" {
			q.Stocked += p.Received
			q.Outstanding += p.Units - p.Received
		}
	}
	for _, c := range o.Consignments {
		if c.Status == "stocked" && c.Late > 0 && o.Purchases[c.Purchase].Vendor == vendor {
			q.Late += c.Units
			q.LateUnitDays += c.Units * c.Late
		}
	}
	return q
}
