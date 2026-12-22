package main

import "network/wire"

type invoice struct {
	Consignment, Status               string
	SubmittedGross, SubmittedTax, Due int
	Submitter, Resolver, Approver     string
	PaidDay                           int
}

func (s *supplyState) submitInvoice(c wire.Command) wire.Result {
	if s.Invoices[c.ID] != nil {
		return result("duplicate")
	}
	d := s.Consignments[c.Ref]
	if d == nil {
		return result("missing")
	}
	if d.Status != "stocked" {
		return result("conflict")
	}
	if d.Invoice != "" {
		return result("duplicate")
	}
	if c.Amount <= 0 || c.Tax < 0 || c.Tax > c.Amount {
		return result("invalid")
	}
	p := s.Purchases[d.Purchase]
	status := "pending"
	if c.Amount != d.Gross || c.Tax != d.Tax {
		status = "disputed"
	}
	s.Invoices[c.ID] = &invoice{
		Consignment: c.Ref, Status: status, SubmittedGross: c.Amount, SubmittedTax: c.Tax,
		Submitter: c.Actor, Due: s.Today + p.Days,
	}
	d.Invoice = c.ID
	p.Invoiced += d.Units
	return result("ok")
}

func (s *supplyState) handleInvoice(c wire.Command, call wire.Call) wire.Result {
	i := s.Invoices[c.ID]
	if i == nil {
		return result("missing")
	}
	d := s.Consignments[i.Consignment]
	p := s.Purchases[d.Purchase]
	switch c.Op {
	case "bill":
		return row(c.ID, i.Consignment, i.SubmittedGross, i.SubmittedTax, i.Due,
			i.Status, i.Submitter, i.Resolver, i.Approver, i.PaidDay)
	case "resolve":
		if i.Status != "disputed" {
			return result("conflict")
		}
		if c.Actor == i.Submitter {
			return result("forbidden")
		}
		if c.Amount != d.Gross || c.Tax != d.Tax {
			return result("mismatch")
		}
		i.Resolver, i.Status = c.Actor, "pending"
	case "approve":
		if i.Status != "pending" {
			return result("conflict")
		}
		if c.Actor == i.Submitter || c.Actor == i.Resolver || c.Actor == d.Clerk || c.Actor == p.Awarder {
			return result("forbidden")
		}
		i.Approver, i.Status = c.Actor, "approved"
	case "remit":
		return i.remit(c.ID, d.Gross, call)
	case "clear":
		return s.clearInvoice(c.ID, i, d, p, call)
	}
	return result("ok")
}
