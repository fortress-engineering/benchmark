package billing

import "network/decision"

type Deposit struct {
	Owner           string
	Amount, Applied int
}

type Allocation struct {
	Invoice, Deposit string
	Amount           int
}

func (a Accounts) Deposit(id, owner string, amount int) decision.Code {
	if a.Deposits[id] != nil {
		return decision.Duplicate
	}
	if amount <= 0 || amount > 200_000_000_000 {
		return decision.Invalid
	}
	a.Deposits[id] = &Deposit{Owner: owner, Amount: amount}
	return decision.OK
}

func (a Accounts) Pay(id, invoice, deposit string, amount int) decision.Code {
	if _, ok := a.Allocations[id]; ok {
		return decision.Duplicate
	}
	i := a.Invoices[invoice]
	if d := i.open(); d != decision.OK {
		return d
	}
	p := a.Deposits[deposit]
	if p == nil {
		return decision.Missing
	}
	if p.Owner != i.Owner {
		return "mismatch"
	}
	if amount <= 0 || amount > i.Balance() {
		return decision.Invalid
	}
	if amount > p.Amount-p.Applied {
		return "funds"
	}
	a.Allocations[id] = Allocation{invoice, deposit, amount}
	p.Applied += amount
	i.Paid += amount
	i.updateStatus()
	return decision.OK
}

type Wallet struct {
	Deposited, Applied, Owed, Overdue int
}

func (a Accounts) Wallet(owner string, today int) Wallet {
	var w Wallet
	for _, p := range a.Deposits {
		if p.Owner == owner {
			w.Deposited += p.Amount
			w.Applied += p.Applied
		}
	}
	for _, i := range a.Invoices {
		if i.Owner == owner {
			w.Owed += i.Balance()
			if today > i.Due {
				w.Overdue += i.Balance()
			}
		}
	}
	return w
}

type Treasury interface {
	Fund(invoice string, amount int) decision.Code
}

func (i *Invoice) Export(id string, treasury Treasury) decision.Code {
	if i == nil {
		return decision.Missing
	}
	if i.Status != "settled" {
		return decision.Conflict
	}
	if i.Exported {
		return decision.OK
	}
	if realized := i.Price.Total - i.Credit; realized > 0 {
		if d := treasury.Fund(id, realized); d != decision.OK {
			return d
		}
	}
	i.Exported = true
	return decision.OK
}
