package application

import "network/internal/domain"

func (s *Supply) invoice(c Command) domain.Fault {
	if s.Bills[c.ID] != nil {
		return duplicate
	}
	load := s.Loads[c.Ref]
	if load == nil {
		return missing
	}
	if load.Status != "stocked" {
		return domain.Conflict
	}
	for _, bill := range s.Bills {
		if bill.Consignment == c.Ref {
			return duplicate
		}
	}
	bill, f := load.Bill(c.Ref, c.Actor, c.Amount, c.Tax, s.Today, s.Purchases[load.Purchase])
	if f == "" {
		s.Bills[c.ID] = bill
	}
	return f
}

func (s *Supply) settlement(c Command, cash Payables) domain.Fault {
	bill := s.Bills[c.ID]
	if bill == nil {
		return missing
	}
	load := s.Loads[bill.Consignment]
	p := s.Purchases[load.Purchase]
	switch c.Op {
	case "resolve":
		return bill.Resolve(c.Actor, c.Amount, c.Tax, *load)
	case "approve":
		return bill.Approve(c.Actor, *load, *p)
	case "remit":
		if bill.Status == "sent" || bill.Status == "paid" {
			return ""
		}
		if bill.Status != "approved" {
			return domain.Conflict
		}
		if f := cash.Payout(c.ID, load.Gross, bill.Approver); f != "" && f != duplicate {
			return f
		}
		bill.Status = "sent"
		return ""
	}
	if bill.Status == "paid" {
		return ""
	}
	if bill.Status != "sent" {
		return domain.Conflict
	}
	proof, f := cash.Payment(c.ID)
	if f != "" {
		return f
	}
	if f = bill.ConfirmPayment(proof, *load, s.Today); f != "" {
		return f
	}
	p.CreditPayment(load.Units, s.Vendors[p.Vendor])
	return ""
}
