package domain

const MaxRentalDeposit = 10_000_000_000

type Renter struct {
	Buyer                                  string
	Insurance, Ceiling, Escrow, Held, Owed int
}

func (w Renter) Available() int { return w.Escrow - w.Held }

func (w *Renter) Insure(expiry int) Fault {
	if expiry <= w.Insurance || expiry > LastRentalDay {
		return Invalid
	}
	w.Insurance = expiry
	return ""
}

type EscrowEntry struct {
	Renter     string
	Amount     int
	Withdrawal bool
}

func (w *Renter) Post(e EscrowEntry) Fault {
	if e.Amount < 1 || e.Amount > MaxRentalDeposit {
		return Invalid
	}
	if e.Withdrawal {
		if e.Amount > w.Available() {
			return "funds"
		}
		w.Escrow -= e.Amount
	} else {
		if e.Amount+w.Escrow > w.Ceiling {
			return "limit"
		}
		w.Escrow += e.Amount
	}
	return ""
}

func (w *Renter) Hold(end, amount int) Fault {
	if end > w.Insurance {
		return "insurance"
	}
	if w.Owed > 0 {
		return "debt"
	}
	if amount > w.Available() {
		return "funds"
	}
	w.Held += amount
	return ""
}

func (w *Renter) Apply(security int, bill *RentalInvoice) {
	bill.Applied = min(security, bill.Total())
	w.Held -= security
	w.Escrow -= bill.Applied
	w.Owed += bill.Owed()
}
