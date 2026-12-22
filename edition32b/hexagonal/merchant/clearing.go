package merchant

import "network/application"

func (m *Register) Send(id string, bank Bank) application.Status {
	return m.clear(id, bank.Send)
}
func (m *Register) Reconcile(id string, bank Bank) application.Status {
	return m.clear(id, bank.Reconcile)
}

// A ready instruction remains immutable across ambiguous delivery. The
// caller chooses whether to send or just observe the bank's evidence.
func (m *Register) clear(id string, observe func(Instruction) application.Status) application.Status {
	t := m.Transfers[id]
	if t == nil {
		return application.Missing
	}
	switch t.Status {
	case "settled", "reversed":
		return application.OK
	case "ready":
	default:
		return application.Conflict
	}
	if status := observe(Instruction{ID: id, Kind: t.Kind, Amount: t.Amount}); status != application.OK {
		return status
	}
	m.Cash -= t.Amount
	m.Reserved -= t.Amount
	m.PostedGross += t.Amount
	m.PostedTax += t.Tax
	t.Status, t.Posted = "settled", m.Period
	if t.Kind == "refund" {
		m.Returns[t.Ref].Status = "refunded"
	}
	return application.OK
}

func (m *Register) Reverse(id, actor string) application.Status {
	t := m.Transfers[id]
	if t == nil {
		return application.Missing
	}
	if t.Status != "settled" {
		return application.Conflict
	}
	if t.participant(actor) {
		return application.Forbidden
	}
	if m.Period <= t.Posted {
		return "open"
	}
	m.Cash += t.Amount
	m.PostedGross -= t.Amount
	m.PostedTax -= t.Tax
	t.Status, t.Reversed = "reversed", m.Period
	if t.Kind == "refund" {
		m.Returns[t.Ref].Status = "reversed"
	}
	return application.OK
}
