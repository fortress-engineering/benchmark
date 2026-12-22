// Package treasury owns cash, holds and bank settlement.
package treasury

import "network/decision"

type Account struct {
	Deposits                               map[string]int
	Transfers                              map[string]*Transfer
	Cash, Reserved, PostedGross, PostedTax int
}

func New() Account {
	return Account{Deposits: make(map[string]int), Transfers: make(map[string]*Transfer)}
}

func (a Account) Available() int { return a.Cash - a.Reserved }

func (a *Account) Fund(id string, amount int) decision.Code {
	if _, ok := a.Deposits[id]; ok {
		return decision.Duplicate
	}
	if amount <= 0 {
		return decision.Invalid
	}
	a.Deposits[id] = amount
	a.Cash += amount
	return decision.OK
}

type Obligation struct {
	Return      string
	Amount, Tax int
}

func (a *Account) Hold(id, actor string, debt Obligation) decision.Code {
	if a.Transfers[id] != nil {
		return decision.Duplicate
	}
	if debt.Amount <= 0 {
		return decision.Invalid
	}
	if debt.Amount > a.Available() {
		return "funds"
	}
	a.Reserved += debt.Amount
	a.Transfers[id] = &Transfer{Obligation: debt, Originator: actor, Status: "held"}
	return decision.OK
}

func (a *Account) Void(id, actor string) decision.Code {
	t := a.Transfers[id]
	if t == nil {
		return decision.Missing
	}
	if t.Status != "held" {
		return decision.Conflict
	}
	if actor != t.Originator {
		return decision.Forbidden
	}
	t.Status = "void"
	a.Reserved -= t.Amount
	return decision.OK
}

// A confirmed posting is emitted only once, even on repeated sends.
// The caller uses this fact to discharge any associated return.
func (a *Account) Clear(id string, period int, inquiry bool, bank Bank) (posted bool, d decision.Code) {
	t := a.Transfers[id]
	if t == nil {
		return false, decision.Missing
	}
	switch t.Status {
	case "settled", "reversed":
		return false, decision.OK
	case "ready":
	default:
		return false, decision.Conflict
	}
	instruction := Instruction{ID: id, Kind: t.Kind(), Amount: t.Amount}
	if d := bank.Confirm(instruction, inquiry); d != decision.OK {
		return false, d
	}
	a.Reserved -= t.Amount
	a.Cash -= t.Amount
	a.PostedGross += t.Amount
	a.PostedTax += t.Tax
	t.Status, t.Posted = "settled", period
	return true, decision.OK
}

func (a *Account) Reverse(id, actor string, period int) decision.Code {
	t := a.Transfers[id]
	if t == nil {
		return decision.Missing
	}
	if t.Status != "settled" {
		return decision.Conflict
	}
	if actor == t.Originator || actor == t.Approver {
		return decision.Forbidden
	}
	if t.Posted >= period {
		return "open"
	}
	t.Status, t.Reversed, t.Restorer = "reversed", period, actor
	a.Cash += t.Amount
	a.PostedGross -= t.Amount
	a.PostedTax -= t.Tax
	return decision.OK
}
