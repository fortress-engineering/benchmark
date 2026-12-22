package domain

type Invoice struct {
	Consignment, Status, Submitter, Resolver, Approver string
	SubmittedGross, SubmittedTax, Due, PaidDay         int
}

func (c Consignment) Bill(id, actor string, gross, tax, today int, p *Purchase) (*Invoice, Fault) {
	if gross <= 0 || tax < 0 || tax > gross {
		return nil, Invalid
	}
	status := "pending"
	if gross != c.Gross || tax != c.Tax {
		status = "disputed"
	}
	p.Invoiced += c.Units
	return &Invoice{Consignment: id, Status: status, Submitter: actor, SubmittedGross: gross, SubmittedTax: tax, Due: today + p.Days}, ""
}

func (i *Invoice) Resolve(actor string, gross, tax int, c Consignment) Fault {
	if i.Status != "disputed" {
		return Conflict
	}
	if actor == i.Submitter {
		return Forbidden
	}
	if gross != c.Gross || tax != c.Tax {
		return "mismatch"
	}
	i.Status, i.Resolver = "pending", actor
	return ""
}

func (i *Invoice) Approve(actor string, c Consignment, p Purchase) Fault {
	if i.Status != "pending" {
		return Conflict
	}
	if actor == i.Submitter || actor == i.Resolver || actor == c.Clerk || actor == p.Awarder {
		return Forbidden
	}
	i.Status, i.Approver = "approved", actor
	return ""
}

type PaymentEvidence struct {
	Status, Kind, Originator string
	Amount                   int
}

func (i *Invoice) ConfirmPayment(proof PaymentEvidence, c Consignment, today int) Fault {
	if proof.Status != "settled" {
		return Waiting
	}
	if proof.Kind != "payout" || proof.Amount != c.Gross || proof.Originator != i.Approver {
		return Disputed
	}
	i.Status, i.PaidDay = "paid", today
	return ""
}
