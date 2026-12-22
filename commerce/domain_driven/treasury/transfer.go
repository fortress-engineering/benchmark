package treasury

import "network/decision"

type Instruction struct {
	ID, Kind string
	Amount   int
}

type Bank interface {
	Confirm(instruction Instruction, inquiry bool) decision.Code
}

type Transfer struct {
	Obligation
	Originator, Approver, Restorer string
	Status                         string
	Posted, Reversed               int
}

func (t Transfer) Kind() string {
	if t.Return != "" {
		return "refund"
	}
	return "payout"
}

func (t *Transfer) Authorize(actor string) decision.Code {
	if t == nil {
		return decision.Missing
	}
	if t.Status != "held" {
		return decision.Conflict
	}
	if actor == t.Originator {
		return decision.Forbidden
	}
	t.Status, t.Approver = "ready", actor
	return decision.OK
}
