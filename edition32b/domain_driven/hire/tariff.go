package hire

import (
	"network/decision"
	"network/rentalaccounts"
)

type Tariff struct {
	Class                   string
	Daily, Included, Excess int
}

func (d Desk) Rate(id string, t Tariff) decision.Code {
	if d.Tariffs[id] != nil {
		return decision.Duplicate
	}
	if d.Register.Classes[t.Class] == nil {
		return decision.Missing
	}
	if t.Daily < 1 || t.Daily > 100000 || t.Included < 0 || t.Included > 10000 || t.Excess < 1 || t.Excess > 10000 {
		return decision.Invalid
	}
	d.Tariffs[id] = &t
	return decision.OK
}

func (t *Tariff) bill(b *Booking, meter, damage int) rentalaccounts.Charges {
	days := b.Days()
	excess := max(0, meter-b.StartingMeter-days*t.Included)
	return rentalaccounts.Charges{
		Hire:   days * t.Daily,
		Late:   max(0, b.Returned-b.End) * 2 * t.Daily,
		Usage:  excess * t.Excess,
		Damage: damage,
	}
}
