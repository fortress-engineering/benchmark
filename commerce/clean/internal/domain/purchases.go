package domain

// A purchase retains the economics of the award even if the vendor's
// payment terms change or the agreement is later rescinded.
type Purchase struct {
	Vendor, Quote, Site, SKU, Awarder, Status string
	Units, Price, Gross, Tax, Arrival, Days   int
	Planned, Received, Invoiced, Paid         int
}

func (t *Tender) Award(q Quote, s *Supplier, plan Plan, actor string) *Purchase {
	t.Status, t.Winner = "awarded", q.ID
	s.Exposure += q.Gross
	return &Purchase{
		Vendor: q.Vendor, Quote: q.ID, Site: plan.Site, SKU: plan.SKU, Awarder: actor, Status: "ordered",
		Units: t.Units, Price: q.Price, Gross: q.Gross, Tax: q.Tax, Arrival: q.Arrival, Days: s.Days,
	}
}

func (p *Purchase) Terminate(actor string, s *Supplier) Fault {
	if p.Status != "ordered" || p.Planned != 0 {
		return Conflict
	}
	if p.Awarder != actor {
		return Forbidden
	}
	p.Status = "terminated"
	s.Exposure -= p.Gross
	return ""
}

// Compute floor(Tax * units / Units) without forming the large product.
func (p Purchase) cumulativeTax(units int) int {
	return (p.Tax/p.Units)*units + (p.Tax%p.Units)*units/p.Units
}

func (p *Purchase) CreditPayment(units int, s *Supplier) {
	p.Paid += units
	if p.Paid == p.Units {
		p.Status = "complete"
		s.Exposure -= p.Gross
	}
}
