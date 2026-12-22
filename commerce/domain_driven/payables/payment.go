package payables

import "network/decision"

type Instruction struct {
	Gross      int
	Originator string
}
type Evidence struct {
	Instruction
	Payout, Settled bool
}
type Cashier interface {
	Pay(id string, i Instruction) decision.Code
	Payment(id string) (Evidence, decision.Code)
}

func (b Bill) instruction() Instruction {
	return Instruction{Gross: b.Allocated.Gross, Originator: b.Approver}
}
func (b *Bill) Remit(id string, c Cashier) decision.Code {
	if b == nil {
		return decision.Missing
	}
	switch b.Status {
	case "sent", "paid":
		return decision.OK
	case "approved":
		if d := c.Pay(id, b.instruction()); d != decision.OK {
			return d
		}
		b.Status = "sent"
		return decision.OK
	default:
		return decision.Conflict
	}
}

// Only a newly confirmed payment can advance the purchase's paid quantity.
func (b *Bill) Clear(id string, today int, c Cashier) (bool, decision.Code) {
	if b == nil {
		return false, decision.Missing
	}
	if b.Status == "paid" {
		return false, decision.OK
	}
	if b.Status != "sent" {
		return false, decision.Conflict
	}
	e, d := c.Payment(id)
	if d != decision.OK {
		return false, d
	}
	if !e.Settled {
		return false, decision.Waiting
	}
	if !e.Payout || e.Instruction != b.instruction() {
		return false, decision.Disputed
	}
	b.PaidDay, b.Status = today, "paid"
	return true, decision.OK
}
