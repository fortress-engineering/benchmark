package rental

import "network/application"

type Movement struct {
	Renter string
	Delta  int
}

func (w *Renter) Available() int { return w.Escrow - w.Held }

func (w *Renter) secure(end, amount int) application.Status {
	if w.Insurance < end {
		return "insurance"
	}
	if w.Owed > 0 {
		return "debt"
	}
	if w.Available() < amount {
		return "funds"
	}
	w.Held += amount
	return application.OK
}

func (w *Renter) apply(security int, bill *Invoice) {
	w.Held -= security
	bill.Applied = min(security, bill.Total())
	w.Escrow -= bill.Applied
	w.Owed += bill.Owed()
}

func (r *Register) Deposit(id, renter string, amount int) application.Status {
	return r.move(id, renter, amount, false)
}

func (r *Register) Withdraw(id, renter string, amount int) application.Status {
	return r.move(id, renter, amount, true)
}

func (r *Register) move(id, renter string, amount int, withdraw bool) application.Status {
	if _, ok := r.Movements[id]; ok {
		return application.Duplicate
	}
	w := r.Renters[renter]
	if w == nil {
		return application.Missing
	}
	if amount <= 0 || amount > maxDeposit {
		return application.Invalid
	}
	if withdraw {
		if amount > w.Available() {
			return "funds"
		}
		amount = -amount
	} else if w.Escrow+amount > w.Ceiling {
		return "limit"
	}
	w.Escrow += amount
	r.Movements[id] = Movement{renter, amount}
	return application.OK
}
