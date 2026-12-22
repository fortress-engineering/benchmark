package application

import "network/internal/domain"

func (m *Merchant) finance(c Command, bank Clearing) domain.Fault {
	t := m.Transfers[c.ID]
	switch c.Op {
	case "fund":
		if m.Deposits[c.ID] {
			return duplicate
		}
		if f := m.Ledger.Deposit(c.Amount); f != "" {
			return f
		}
		m.Deposits[c.ID] = true
		return ""
	case "payout", "refund":
		if t != nil {
			return duplicate
		}
		var fault domain.Fault
		if c.Op == "refund" {
			r := m.Returns[c.Ref]
			if r == nil {
				return missing
			}
			t, fault = m.Ledger.HoldRefund(c.Ref, r, c.Actor)
		} else {
			t, fault = m.Ledger.HoldPayout(c.Amount, c.Actor)
		}
		if fault != "" {
			return fault
		}
		m.Transfers[c.ID] = t
		return ""
	}
	if t == nil {
		return missing
	}
	r := m.Returns[t.ReturnID]
	switch c.Op {
	case "void":
		return m.Ledger.Void(t, r, c.Actor)
	case "authorize":
		return t.Authorize(c.Actor)
	case "reverse":
		return m.Ledger.Reverse(t, r, c.Actor)
	case "send", "reconcile":
		switch t.Status {
		case "settled", "reversed":
			return ""
		case "ready":
			// A lost acknowledgement preserves this exact intent for reconciliation.
			switch f := bank.Clear(c.ID, t.Kind, t.Amount, c.Op == "reconcile"); f {
			case "":
				return m.Ledger.Settle(t, r)
			case "absent":
				return "unmatched"
			case "mismatch":
				return domain.Disputed
			default:
				return f
			}
		default:
			return domain.Conflict
		}
	}
	return unknown
}

func (m *Merchant) report(c Command) domain.Fault {
	switch c.Op {
	case "statement":
		if m.Lines[c.ID] != nil {
			return duplicate
		}
		t := m.Transfers[c.Ref]
		if t == nil {
			return missing
		}
		if !t.AcceptsEvidence() {
			return domain.Conflict
		}
		if c.Amount <= 0 {
			return domain.Invalid
		}
		if _, ok := m.LineFor[c.Ref]; ok {
			return duplicate
		}
		m.Lines[c.ID] = t.Statement(c.Ref, c.Amount, c.Actor)
		m.LineFor[c.Ref] = c.ID
	case "match", "correct":
		line := m.Lines[c.ID]
		if line == nil {
			return missing
		}
		return line.Resolve(m.Transfers[line.TransferID], c.Actor, c.Op == "correct", c.Amount, m.Ledger.Period)
	case "close":
		evidence := make(map[string]*domain.Line, len(m.Lines))
		for ref, id := range m.LineFor {
			evidence[ref] = m.Lines[id]
		}
		book, f := m.Ledger.Close(c.Day, evidence, m.Transfers)
		if f != "" {
			return f
		}
		m.Books[c.Day] = book
	case "amend":
		if _, ok := m.Amendments[c.ID]; ok {
			return duplicate
		}
		if _, ok := m.Books[c.Day]; !ok {
			return missing
		}
		t := m.Transfers[c.Ref]
		if t == nil {
			return missing
		}
		a := domain.Amendment{TransferID: c.Ref, OriginalPeriod: c.Day, Amount: c.Amount, Actor: c.Actor, BookingPeriod: m.Ledger.Period}
		if f := m.Ledger.Amend(t, a); f != "" {
			return f
		}
		m.Amendments[c.ID] = a
	default:
		return unknown
	}
	return ""
}
