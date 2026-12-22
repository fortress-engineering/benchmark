// Package rentalaccounts keeps refundable deposits separate from assessed debts.
package rentalaccounts

import "network/decision"

type Accounts struct {
	Renters   map[string]*Wallet
	Movements map[string]Movement
	Invoices  map[string]*Invoice
	Payments  map[string]Payment
}

func New() Accounts {
	return Accounts{Renters: map[string]*Wallet{}, Movements: map[string]Movement{}, Invoices: map[string]*Invoice{}, Payments: map[string]Payment{}}
}

type Wallet struct {
	Buyer                            string
	Insurance, Ceiling, Escrow, Held int
}

type Movement struct {
	Renter string
	Amount int
}

func (w *Wallet) Available() int { return w.Escrow - w.Held }

func (a Accounts) Move(id, renter string, amount int, withdraw bool) decision.Code {
	if _, ok := a.Movements[id]; ok {
		return decision.Duplicate
	}
	w := a.Renters[renter]
	if w == nil {
		return decision.Missing
	}
	if amount <= 0 || amount > 10000000000 {
		return decision.Invalid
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
	a.Movements[id] = Movement{Renter: renter, Amount: amount}
	return decision.OK
}

func (a Accounts) Hold(renter string, end, amount int) decision.Code {
	w := a.Renters[renter]
	if w.Insurance < end {
		return "insurance"
	}
	if a.Owed(renter) > 0 {
		return "debt"
	}
	if w.Available() < amount {
		return "funds"
	}
	w.Held += amount
	return decision.OK
}

func (w *Wallet) Release(amount int) { w.Held -= amount }
