package rentalaccounts

import "network/decision"

type Credit interface {
	Standing(buyer string) (active bool, pastDue int, d decision.Code)
}

func eligible(buyer string, credit Credit) decision.Code {
	active, due, d := credit.Standing(buyer)
	if d != decision.OK {
		return d
	}
	if !active || due != 0 {
		return "credit"
	}
	return decision.OK
}

func (a Accounts) Enroll(id, buyer string, ceiling, expiry, today int, credit Credit) decision.Code {
	if a.Renters[id] != nil {
		return decision.Duplicate
	}
	for _, w := range a.Renters {
		if w.Buyer == buyer {
			return decision.Duplicate
		}
	}
	if ceiling <= 0 || ceiling > 10000000000 || expiry < today || expiry > 365000 {
		return decision.Invalid
	}
	if d := eligible(buyer, credit); d != decision.OK {
		return d
	}
	a.Renters[id] = &Wallet{Buyer: buyer, Insurance: expiry, Ceiling: ceiling}
	return decision.OK
}

func (w *Wallet) Insure(expiry int) decision.Code {
	if w == nil {
		return decision.Missing
	}
	if expiry <= w.Insurance || expiry > 365000 {
		return decision.Invalid
	}
	w.Insurance = expiry
	return decision.OK
}

func (a Accounts) Verify(renter string, credit Credit) decision.Code {
	if a.Owed(renter) > 0 {
		return "debt"
	}
	return eligible(a.Renters[renter].Buyer, credit)
}
