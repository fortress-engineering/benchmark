package returns

import "network/decision"

type Request struct {
	Order, Site, Requester string
	Units                  int
}
type Claim struct {
	Request
	SKU string
	Value
	Status, Disposition, Inspector, Approver string
}

// Inspection is the warehouse evidence required by the merchant.
type Inspection struct {
	Order, Site, SKU       string
	Units                  int
	Disposition, Inspector string
}

type Receiving interface {
	Dock(id string, claim Claim) decision.Code
	Inspect(id string) (Inspection, decision.Code)
}

func (c *Claim) CanShip() decision.Code {
	if c == nil {
		return decision.Missing
	}
	if c.Status != "authorized" {
		return decision.Conflict
	}
	return decision.OK
}

func (c *Claim) Collect(id string, inTransit bool, receiving Receiving) decision.Code {
	if c == nil {
		return decision.Missing
	}
	if c.Status != "authorized" {
		return decision.OK
	}
	if inTransit {
		return decision.Waiting
	}
	if d := receiving.Dock(id, *c); d != decision.OK {
		return d
	}
	c.Status = "docked"
	return decision.OK
}

func (c *Claim) Confirm(id, actor string, receiving Receiving) decision.Code {
	if c == nil {
		return decision.Missing
	}
	if c.Status != "docked" {
		return decision.Conflict
	}
	if actor == c.Requester {
		return decision.Forbidden
	}
	evidence, d := receiving.Inspect(id)
	if d != decision.OK {
		return d
	}
	if evidence.Disposition == "pending" {
		return decision.Waiting
	}
	if evidence.Order != c.Order || evidence.Site != c.Site || evidence.SKU != c.SKU || evidence.Units != c.Units ||
		(evidence.Disposition != "release" && evidence.Disposition != "scrap") || evidence.Inspector == "" || evidence.Inspector == "-" {
		return decision.Disputed
	}
	if actor == evidence.Inspector {
		return decision.Forbidden
	}
	c.Status, c.Approver = "approved", actor
	c.Disposition, c.Inspector = evidence.Disposition, evidence.Inspector
	return decision.OK
}

func (c *Claim) Refund(actor string) (Value, decision.Code) {
	if c == nil {
		return Value{}, decision.Missing
	}
	if c.Status != "approved" {
		return Value{}, decision.Conflict
	}
	if actor == c.Requester || actor == c.Approver {
		return Value{}, decision.Forbidden
	}
	c.Status = "reserved"
	return c.Value, decision.OK
}

// Refund transitions are only triggered by the corresponding transfer.
func (c *Claim) advance(from, to string) {
	if c == nil || c.Status != from {
		panic("inconsistent refund commitment")
	}
	c.Status = to
}
func (c *Claim) Voided()   { c.advance("reserved", "approved") }
func (c *Claim) Paid()     { c.advance("reserved", "refunded") }
func (c *Claim) Restored() { c.advance("refunded", "reversed") }
