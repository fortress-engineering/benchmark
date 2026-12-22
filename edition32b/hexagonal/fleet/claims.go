package fleet

import "network/application"

type Claim struct {
	Cargo, Filer, Insurer, Status string
	Amount, Recovered             int
}

func (f *Fleet) File(id, cargo, actor string, deductible int) application.Status {
	if f.Claims[id] != nil {
		return application.Duplicate
	}
	cost, s := f.Cost(cargo)
	if s != application.OK {
		return s
	}
	c := f.Cargo[cargo]
	if c.Claim != "" {
		return application.Duplicate
	}
	t := f.Trips[c.Trip]
	if actor == t.Driver || actor == t.Receiver {
		return application.Forbidden
	}
	if deductible < 0 || deductible > 1000000 {
		return application.Invalid
	}
	amount := cost.Exposure() - deductible
	if amount <= 0 {
		return "excluded"
	}
	if f.Today > c.Discharge+30 {
		return "late"
	}
	c.Claim = id
	f.Claims[id] = &Claim{Cargo: cargo, Filer: actor, Status: "filed", Amount: amount}
	return application.OK
}

func (f *Fleet) Settle(id, actor string, amount int) application.Status {
	c := f.Claims[id]
	if c == nil {
		return application.Missing
	}
	if c.Status != "filed" {
		return application.Conflict
	}
	if c.Filer == actor {
		return application.Forbidden
	}
	if amount < 0 || amount > c.Amount {
		return application.Invalid
	}
	c.Insurer, c.Recovered, c.Status = actor, amount, "settled"
	return application.OK
}
