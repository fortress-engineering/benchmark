package rental

import "network/application"

type Renter struct {
	Buyer                                  string
	Insurance, Ceiling, Escrow, Held, Owed int
}

const maxDeposit = 10_000_000_000

func credit(buyer string, office CreditOffice) application.Status {
	a, s := office.Account(buyer)
	if s != application.OK {
		return s
	}
	if !a.Active || a.PastDue != 0 {
		return "credit"
	}
	return application.OK
}

func (r *Register) Enroll(id, buyer string, ceiling, expiry int, office CreditOffice) application.Status {
	if r.Renters[id] != nil {
		return application.Duplicate
	}
	for _, other := range r.Renters {
		if other.Buyer == buyer {
			return application.Duplicate
		}
	}
	if ceiling <= 0 || ceiling > maxDeposit || expiry < r.Today || expiry > lastDay {
		return application.Invalid
	}
	if s := credit(buyer, office); s != application.OK {
		return s
	}
	r.Renters[id] = &Renter{Buyer: buyer, Insurance: expiry, Ceiling: ceiling}
	return application.OK
}

func (r *Register) Insure(id string, expiry int) application.Status {
	w := r.Renters[id]
	if w == nil {
		return application.Missing
	}
	if expiry <= w.Insurance || expiry > lastDay {
		return application.Invalid
	}
	w.Insurance = expiry
	return application.OK
}
