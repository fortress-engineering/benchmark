package main

import "network/wire"

type transfer struct {
	Kind, Ref, Status    string
	Amount, Tax          int
	Originator, Approver string
	Posted, Reversed     int
	StatementID          string
	Adjustments          int
}

func (m *merchantState) fund(c wire.Command) wire.Result {
	if _, exists := m.Deposits[c.ID]; exists {
		return result("duplicate")
	}
	if c.Amount <= 0 {
		return result("invalid")
	}
	m.Deposits[c.ID] = c.Amount
	m.Cash += c.Amount
	return result("ok")
}

func (m *merchantState) hold(c wire.Command) wire.Result {
	if m.Transfers[c.ID] != nil {
		return result("duplicate")
	}
	t := &transfer{Kind: c.Op, Originator: c.Actor, Status: "held"}
	if c.Op == "refund" {
		r := m.Returns[c.Ref]
		if r == nil {
			return result("missing")
		}
		if r.Status != "approved" {
			return result("conflict")
		}
		if c.Actor == r.Requester || c.Actor == r.Approver {
			return result("forbidden")
		}
		t.Ref, t.Amount, t.Tax = c.Ref, r.Gross, r.Tax
	} else {
		if c.Amount <= 0 {
			return result("invalid")
		}
		t.Amount = c.Amount
	}
	if m.Cash-m.Reserved < t.Amount {
		return result("funds")
	}
	m.Reserved += t.Amount
	m.Transfers[c.ID] = t
	if t.Kind == "refund" {
		m.Returns[t.Ref].Status = "reserved"
	}
	return result("ok")
}

func (m *merchantState) handleTransfer(c wire.Command, call wire.Call) wire.Result {
	t := m.Transfers[c.ID]
	if t == nil {
		return result("missing")
	}
	switch c.Op {
	case "payment":
		fields := []any{t.Kind, t.Ref, t.Amount, t.Tax, t.Status}
		if c.Version != 1 {
			fields = append(fields, t.Originator, t.Approver, t.Posted, t.Reversed)
		}
		return row(c.ID, fields...)
	case "void":
		if t.Status != "held" {
			return result("conflict")
		}
		if c.Actor != t.Originator {
			return result("forbidden")
		}
		t.Status = "void"
		m.Reserved -= t.Amount
		if t.Kind == "refund" {
			m.Returns[t.Ref].Status = "approved"
		}
	case "authorize":
		if t.Status != "held" {
			return result("conflict")
		}
		if c.Actor == t.Originator {
			return result("forbidden")
		}
		t.Status, t.Approver = "ready", c.Actor
	case "send", "reconcile":
		return m.settle(t, c, call)
	case "reverse":
		return m.reverse(t, c.Actor)
	}
	return result("ok")
}

// Only the previously committed intent supplies bank terms. A missing
// acknowledgement leaves the hold intact for a retry or reconciliation.
func (m *merchantState) settle(t *transfer, c wire.Command, call wire.Call) wire.Result {
	if t.Status == "settled" || t.Status == "reversed" {
		return result("ok")
	}
	if t.Status != "ready" {
		return result("conflict")
	}
	reply := contact(call, "bank", wire.Command{
		Op: c.Op, ID: c.ID, Kind: t.Kind, Amount: t.Amount,
	})
	switch reply.Code {
	case "absent":
		return result("unmatched")
	case "mismatch":
		return result("disputed")
	case "ok":
		m.Cash -= t.Amount
		m.Reserved -= t.Amount
		m.PostedGross += t.Amount
		m.PostedTax += t.Tax
		t.Status, t.Posted = "settled", m.Period
		if t.Kind == "refund" {
			m.Returns[t.Ref].Status = "refunded"
		}
		return result("ok")
	default:
		return reply
	}
}

func (t *transfer) participant(actor string) bool {
	return actor == t.Originator || actor == t.Approver
}

func (m *merchantState) reverse(t *transfer, actor string) wire.Result {
	if t.Status != "settled" {
		return result("conflict")
	}
	if t.participant(actor) {
		return result("forbidden")
	}
	if t.Posted == m.Period {
		return result("open")
	}
	t.Status, t.Reversed = "reversed", m.Period
	m.Cash += t.Amount
	m.PostedGross -= t.Amount
	m.PostedTax -= t.Tax
	if t.Kind == "refund" {
		m.Returns[t.Ref].Status = "reversed"
	}
	return result("ok")
}
