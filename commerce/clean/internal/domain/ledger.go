package domain

type Transfer struct {
	Kind, ReturnID, Status, Originator, Approver string
	Amount, Tax, Posted, Reversed, Adjustment    int
}

type Book struct {
	PostedGross, PostedTax, Cash, Reserved, Amendments int
}

type Ledger struct {
	Book
	Period int
}

func (l Ledger) Available() int { return l.Cash - l.Reserved }

func (l *Ledger) Deposit(amount int) Fault {
	if amount <= 0 {
		return Invalid
	}
	l.Cash += amount
	return ""
}

func (l *Ledger) HoldPayout(amount int, actor string) (*Transfer, Fault) {
	if amount <= 0 {
		return nil, Invalid
	}
	if amount > l.Available() {
		return nil, "funds"
	}
	l.Reserved += amount
	return &Transfer{Kind: "payout", Amount: amount, Originator: actor, Status: "held"}, ""
}
func (l *Ledger) HoldRefund(id string, r *Return, actor string) (*Transfer, Fault) {
	if r.Status != "approved" {
		return nil, Conflict
	}
	if r.Requester == actor || r.Approver == actor {
		return nil, Forbidden
	}
	if r.Gross > l.Available() {
		return nil, "funds"
	}
	l.Reserved += r.Gross
	r.Status = "reserved"
	return &Transfer{Kind: "refund", ReturnID: id, Amount: r.Gross, Tax: r.Tax, Originator: actor, Status: "held"}, ""
}

func (t *Transfer) Authorize(actor string) Fault {
	if t.Status != "held" {
		return Conflict
	}
	if t.Originator == actor {
		return Forbidden
	}
	t.Status, t.Approver = "ready", actor
	return ""
}

func (l *Ledger) Void(t *Transfer, r *Return, actor string) Fault {
	if t.Status != "held" {
		return Conflict
	}
	if t.Originator != actor {
		return Forbidden
	}
	t.Status = "void"
	l.Reserved -= t.Amount
	if r != nil {
		r.Status = "approved"
	}
	return ""
}

func (l *Ledger) Settle(t *Transfer, r *Return) Fault {
	if t.Status != "ready" {
		return Conflict
	}
	l.Cash -= t.Amount
	l.Reserved -= t.Amount
	l.PostedGross += t.Amount
	l.PostedTax += t.Tax
	t.Status, t.Posted = "settled", l.Period
	if r != nil {
		r.Status = "refunded"
	}
	return ""
}
func (t Transfer) Independent(actor string) bool {
	return actor != t.Originator && actor != t.Approver
}

func (l *Ledger) Reverse(t *Transfer, r *Return, actor string) Fault {
	if t.Status != "settled" {
		return Conflict
	}
	if !t.Independent(actor) {
		return Forbidden
	}
	if l.Period <= t.Posted {
		return "open"
	}
	l.Cash += t.Amount
	l.PostedGross -= t.Amount
	l.PostedTax -= t.Tax
	t.Status, t.Reversed = "reversed", l.Period
	if r != nil {
		r.Status = "reversed"
	}
	return ""
}
