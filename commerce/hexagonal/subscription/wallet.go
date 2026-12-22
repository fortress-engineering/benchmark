package subscription

import "network/application"

type Deposit struct {
	Owner           string
	Amount, Applied int
}

type Allocation struct {
	Invoice, Deposit string
	Amount           int
}

type Wallet struct {
	Deposited, Applied, Owed, Overdue int
}

func (w Wallet) Available() int { return w.Deposited - w.Applied }

func (r *Register) Wallet(owner string) Wallet {
	var w Wallet
	for _, d := range r.Deposits {
		if d.Owner == owner {
			w.Deposited += d.Amount
			w.Applied += d.Applied
		}
	}
	for _, i := range r.Invoices {
		if i.Owner == owner {
			w.Owed += i.Balance()
			if r.Today > i.Due {
				w.Overdue += i.Balance()
			}
		}
	}
	return w
}

func (r *Register) Deposit(id, owner string, amount int) application.Status {
	if r.Deposits[id] != nil {
		return application.Duplicate
	}
	if amount < 1 || amount > 200_000_000_000 {
		return application.Invalid
	}
	r.Deposits[id] = &Deposit{Owner: owner, Amount: amount}
	return application.OK
}

func (r *Register) Pay(id, invoice, deposit string, amount int) application.Status {
	if _, exists := r.Allocations[id]; exists {
		return application.Duplicate
	}
	i := r.Invoices[invoice]
	if i == nil {
		return application.Missing
	}
	if i.Status != "open" {
		return application.Conflict
	}
	d := r.Deposits[deposit]
	if d == nil {
		return application.Missing
	}
	if d.Owner != i.Owner {
		return "mismatch"
	}
	if amount < 1 || amount > i.Balance() {
		return application.Invalid
	}
	if amount > d.Amount-d.Applied {
		return "funds"
	}
	r.Allocations[id] = Allocation{Invoice: invoice, Deposit: deposit, Amount: amount}
	d.Applied += amount
	i.Paid += amount
	i.updateBalanceStatus()
	return application.OK
}

func (i *Invoice) updateBalanceStatus() {
	i.Status = "open"
	if i.Balance() == 0 {
		i.Status = "settled"
	}
}
