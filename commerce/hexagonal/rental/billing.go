package rental

import "network/application"

type Invoice struct {
	Inspector                                string
	Hire, Late, Usage, Damage, Applied, Paid int
	Transferred                              bool
}

func (t *Rate) bill(b *Booking, inspector string, damage int) *Invoice {
	days := b.End - b.Start + 1
	excess := max(0, b.EndMeter-b.StartMeter-t.Included*days)
	return &Invoice{Inspector: inspector, Hire: days * t.Daily,
		Late: 2 * t.Daily * max(0, b.Returned-b.End), Usage: excess * t.Excess, Damage: damage}
}

func (i *Invoice) Total() int { return i.Hire + i.Late + i.Usage + i.Damage }
func (i *Invoice) Owed() int  { return i.Total() - i.Applied - i.Paid }

func (r *Register) Invoice(id string) (*Invoice, application.Status) {
	b := r.Bookings[id]
	if b == nil {
		return nil, application.Missing
	}
	if b.Invoice == nil {
		return nil, application.Conflict
	}
	return b.Invoice, application.OK
}

type Payment struct {
	Booking string
	Amount  int
}

func (r *Register) Pay(id, booking, actor string, amount int) application.Status {
	if _, ok := r.Payments[id]; ok {
		return application.Duplicate
	}
	i, s := r.Invoice(booking)
	if s != application.OK {
		return s
	}
	if actor != r.Bookings[booking].Renter {
		return application.Forbidden
	}
	if amount <= 0 || amount > i.Owed() || amount > 200_000_000_000 {
		return application.Invalid
	}
	r.Payments[id] = Payment{booking, amount}
	i.Paid += amount
	r.Renters[actor].Owed -= amount
	return application.OK
}

func (r *Register) Settle(id string, treasury Treasury) application.Status {
	i, s := r.Invoice(id)
	if s != application.OK {
		return s
	}
	if i.Transferred {
		return application.OK
	}
	if i.Owed() != 0 {
		return "balance"
	}
	if s := treasury.Fund(id, i.Total()); s != application.OK {
		return s
	}
	i.Transferred = true
	return application.OK
}

type Liability struct{ Owed, Days int }

func (r *Register) Liens(renter string) map[string]Liability {
	owed := make(map[string]Liability)
	for id, b := range r.Bookings {
		if b.Renter == renter && b.Invoice != nil && b.Invoice.Owed() > 0 {
			owed[id] = Liability{b.Invoice.Owed(), r.Today - b.Returned}
		}
	}
	return owed
}
