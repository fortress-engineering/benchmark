package domain

type RentalInvoice struct {
	Inspector                                string
	Hire, Late, Usage, Damage, Applied, Paid int
	Transferred                              bool
}

func (r RentalRate) Bill(b Booking, meter, damage int, inspector string) *RentalInvoice {
	days := b.Days()
	excess := max(0, meter-b.StartMeter-days*r.Included)
	return &RentalInvoice{
		Inspector: inspector, Hire: days * r.Daily,
		Late:  max(0, b.Returned-b.End) * 2 * r.Daily,
		Usage: excess * r.Excess, Damage: damage,
	}
}

func (i RentalInvoice) Total() int { return i.Hire + i.Late + i.Usage + i.Damage }
func (i RentalInvoice) Owed() int  { return i.Total() - i.Applied - i.Paid }

type RentalPayment struct {
	Booking, Actor string
	Amount         int
}

func (b *Booking) Pay(p RentalPayment, w *Renter) Fault {
	if b.Invoice == nil {
		return Conflict
	}
	if b.Renter != p.Actor {
		return Forbidden
	}
	if p.Amount < 1 || p.Amount > 200_000_000_000 || p.Amount > b.Invoice.Owed() {
		return Invalid
	}
	b.Invoice.Paid += p.Amount
	w.Owed -= p.Amount
	return ""
}

type AssetPerformance struct{ Billed, Collected, Transferred, ServiceCost, Depreciation int }

func (p *AssetPerformance) Include(i RentalInvoice) {
	p.Billed += i.Total()
	p.Collected += i.Applied + i.Paid
	if i.Transferred {
		p.Transferred += i.Total()
	}
}
func (p AssetPerformance) Net() int { return p.Billed - p.ServiceCost - p.Depreciation }
