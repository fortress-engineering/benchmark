package merchant

import "network/application"

type Balance struct {
	Cash, Reserved, PostedGross, PostedTax, Period, Delta int
}

func (b Balance) Available() int { return b.Cash - b.Reserved }

type Transfer struct {
	Kind, Ref                    string
	Amount, Tax                  int
	Status, Originator, Approver string
	Posted, Reversed             int
}

func (t *Transfer) participant(actor string) bool {
	return actor == t.Originator || actor == t.Approver
}

func (m *Register) Fund(id string, amount int) application.Status {
	if _, ok := m.Deposits[id]; ok {
		return application.Duplicate
	}
	if amount <= 0 {
		return application.Invalid
	}
	m.Deposits[id] = amount
	m.Cash += amount
	return application.OK
}

func (m *Register) Payout(id string, amount int, actor string) application.Status {
	if m.Transfers[id] != nil {
		return application.Duplicate
	}
	if amount <= 0 {
		return application.Invalid
	}
	return m.hold(id, &Transfer{Kind: "payout", Amount: amount, Originator: actor})
}

func (m *Register) Refund(id, ref, actor string) application.Status {
	if m.Transfers[id] != nil {
		return application.Duplicate
	}
	r := m.Returns[ref]
	if r == nil {
		return application.Missing
	}
	if r.Status != "approved" {
		return application.Conflict
	}
	if r.Requester == actor || r.Approver == actor {
		return application.Forbidden
	}
	return m.hold(id, &Transfer{Kind: "refund", Ref: ref, Amount: r.Gross, Tax: r.Tax, Originator: actor})
}

func (m *Register) hold(id string, t *Transfer) application.Status {
	if m.Available() < t.Amount {
		return "funds"
	}
	m.Reserved += t.Amount
	t.Status = "held"
	m.Transfers[id] = t
	if t.Kind == "refund" {
		m.Returns[t.Ref].Status = "reserved"
	}
	return application.OK
}

func (m *Register) Void(id, actor string) application.Status {
	t := m.Transfers[id]
	if t == nil {
		return application.Missing
	}
	if t.Status != "held" {
		return application.Conflict
	}
	if t.Originator != actor {
		return application.Forbidden
	}
	m.Reserved -= t.Amount
	t.Status = "void"
	if t.Kind == "refund" {
		m.Returns[t.Ref].Status = "approved"
	}
	return application.OK
}

func (m *Register) Authorize(id, actor string) application.Status {
	t := m.Transfers[id]
	if t == nil {
		return application.Missing
	}
	if t.Status != "held" {
		return application.Conflict
	}
	if t.Originator == actor {
		return application.Forbidden
	}
	t.Status, t.Approver = "ready", actor
	return application.OK
}
