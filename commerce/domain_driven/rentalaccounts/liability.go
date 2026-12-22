package rentalaccounts

import "network/decision"

type Charges struct{ Hire, Late, Usage, Damage int }

func (c Charges) Total() int { return c.Hire + c.Late + c.Usage + c.Damage }

type Invoice struct {
	Charges
	Renter, Asset           string
	Returned, Applied, Paid int
	Transferred             bool
}

func (i *Invoice) Owed() int { return i.Total() - i.Applied - i.Paid }

func (a Accounts) Issue(id, renter, asset string, returned, security int, c Charges) {
	w := a.Renters[renter]
	w.Release(security)
	applied := min(security, c.Total())
	w.Escrow -= applied
	a.Invoices[id] = &Invoice{Charges: c, Renter: renter, Asset: asset, Returned: returned, Applied: applied}
}

func (a Accounts) Owed(renter string) int {
	sum := 0
	for _, i := range a.Invoices {
		if i.Renter == renter {
			sum += i.Owed()
		}
	}
	return sum
}

type Payment struct {
	Booking string
	Amount  int
}

func (a Accounts) Pay(id, booking, actor string, amount int, assessed decision.Code) decision.Code {
	if _, ok := a.Payments[id]; ok {
		return decision.Duplicate
	}
	if assessed != decision.OK {
		return assessed
	}
	i := a.Invoices[booking]
	if actor != i.Renter {
		return decision.Forbidden
	}
	if amount < 1 || amount > 200000000000 || amount > i.Owed() {
		return decision.Invalid
	}
	i.Paid += amount
	a.Payments[id] = Payment{Booking: booking, Amount: amount}
	return decision.OK
}

type Treasury interface {
	Fund(id string, amount int) decision.Code
}

func (i *Invoice) Settle(id string, peer Treasury) decision.Code {
	if i.Transferred {
		return decision.OK
	}
	if i.Owed() != 0 {
		return "balance"
	}
	if d := peer.Fund(id, i.Total()); d != decision.OK {
		return d
	}
	i.Transferred = true
	return decision.OK
}

type Revenue struct{ Billed, Collected, Transferred int }

func (a Accounts) Revenue(asset string) Revenue {
	var r Revenue
	for _, i := range a.Invoices {
		if i.Asset != asset {
			continue
		}
		r.Billed += i.Total()
		r.Collected += i.Applied + i.Paid
		if i.Transferred {
			r.Transferred += i.Total()
		}
	}
	return r
}
