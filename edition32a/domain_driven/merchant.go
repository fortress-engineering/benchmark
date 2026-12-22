package main

import (
	"errors"

	"pilot/returns"
	"pilot/settlement"
	"pilot/wire"
)

// Both contexts commit in one host snapshot. A grant translates to a payable
// by key and amount alone. Money adjustments never reopen a return.
type merchant struct {
	Returns  returns.Register
	Payments settlement.Book
}

func (m *merchant) apply(c wire.Command, bank wire.Bank) error {
	switch c.Op {
	case "import":
		return m.Returns.Import(c.ID, c.Units, c.Total)
	case "grant":
		granted, err := m.Returns.Grant(c.Key, c.ID, c.Units)
		if err != nil {
			return err
		}
		if granted != nil {
			m.Payments.Recognize(granted.Key, granted.Cents)
		}
	case "send", "reconcile":
		return m.Payments.Post(c.Key, confirmation(bank, c.Op))
	case "reverse":
		return m.Payments.Reverse(c.Key)
	case "close":
		m.Payments.Close()
	case "report":
	default:
		return errors.New("unknown")
	}
	return nil
}

func (m *merchant) view(code string, version int) wire.View {
	out := wire.View{
		Code: code, Period: m.Payments.Period, Net: m.Payments.Net,
		Remaining: make(map[string]int),
	}
	for id, shipment := range m.Returns.Shipments {
		out.Remaining[id] = shipment.Remaining()
	}
	if version == 1 {
		return out
	}
	out.Closed = m.Payments.Closed
	out.Credits = make(map[string]wire.Credit)
	for key, claim := range m.Returns.Claims {
		payment := m.Payments.Obligations[key]
		out.Credits[key] = wire.Credit{
			ID: claim.OrderID, Units: claim.Units, Amount: payment.Cents,
			Status: payment.Status(), Posted: payment.Posted, Reversed: payment.Reversed,
		}
	}
	return out
}
