package rental

import "network/wire"

type invoice struct {
	Hire, Late, Usage, Damage, Total, Applied, Paid int
	Transferred                                     bool
}

type payment struct {
	Booking string
	Amount  int
}

func (b *booking) bill(rate *tariff, meter, damage int) *invoice {
	duration := b.End - b.Start + 1
	excess := max(0, meter-b.StartMeter-rate.Allowance*duration)
	i := &invoice{
		Hire:   duration * rate.Daily,
		Late:   max(0, b.Returned-b.End) * 2 * rate.Daily,
		Usage:  excess * rate.Excess,
		Damage: damage,
	}
	i.Total = i.Hire + i.Late + i.Usage + i.Damage
	i.Applied = min(i.Total, b.Security)
	return i
}

func (i *invoice) owed() int { return i.Total - i.Applied - i.Paid }

func (i *invoice) view(c wire.Command) wire.Result {
	if c.Version == 1 {
		return row(c.ID, i.Hire, i.Late, i.Usage, i.Damage, i.Total, i.Applied)
	}
	return row(c.ID, i.Hire, i.Late, i.Usage, i.Damage, i.Total, i.Applied, i.Paid, i.owed())
}

func (r *registry) pay(c wire.Command) wire.Result {
	if _, used := r.Payments[c.ID]; used {
		return result("duplicate")
	}
	b := r.Bookings[c.Ref]
	if b == nil {
		return result("missing")
	}
	if b.Invoice == nil {
		return result("conflict")
	}
	if c.Actor != b.Renter {
		return result("forbidden")
	}
	if c.Amount <= 0 || c.Amount > 200_000_000_000 || c.Amount > b.Invoice.owed() {
		return result("invalid")
	}
	r.Payments[c.ID] = payment{Booking: c.Ref, Amount: c.Amount}
	b.Invoice.Paid += c.Amount
	return result("ok")
}

func (i *invoice) settle(id string, call wire.Call) wire.Result {
	if i.Transferred {
		return result("ok")
	}
	if i.owed() != 0 {
		return result("balance")
	}
	reply := contact(call, "merchant", wire.Command{Op: "fund", ID: "L~" + id, Amount: i.Total})
	if reply.Code != "ok" && reply.Code != "duplicate" {
		return reply
	}
	i.Transferred = true
	return result("ok")
}
