package application

import "network/internal/domain"

func checkRentalCredit(p RentalCredit, buyer string) domain.Fault {
	status, due, f := p.Account(buyer)
	if f != "" {
		return f
	}
	if status != "active" || due != 0 {
		return "credit"
	}
	return ""
}

func (r *Rental) wallet(c Command, p RentalCredit) domain.Fault {
	switch c.Op {
	case "renter":
		if r.Renters[c.ID] != nil {
			return duplicate
		}
		for _, w := range r.Renters {
			if w.Buyer == c.Ref {
				return duplicate
			}
		}
		if c.Amount < 1 || c.Amount > domain.MaxRentalDeposit || c.Day < r.Today || c.Day > domain.LastRentalDay {
			return domain.Invalid
		}
		if f := checkRentalCredit(p, c.Ref); f != "" {
			return f
		}
		r.Renters[c.ID] = &domain.Renter{Buyer: c.Ref, Insurance: c.Day, Ceiling: c.Amount}
		return ""
	case "insure":
		w := r.Renters[c.ID]
		if w == nil {
			return missing
		}
		return w.Insure(c.Day)
	}
	if _, ok := r.Entries[c.ID]; ok {
		return duplicate
	}
	w := r.Renters[c.Ref]
	if w == nil {
		return missing
	}
	e := domain.EscrowEntry{Renter: c.Ref, Amount: c.Amount, Withdrawal: c.Op == "withdraw"}
	if f := w.Post(e); f != "" {
		return f
	}
	r.Entries[c.ID] = e
	return ""
}

func (r *Rental) collect(c Command, p RentalFunds) domain.Fault {
	if c.Op == "pay" {
		if _, ok := r.Payments[c.ID]; ok {
			return duplicate
		}
		b := r.Bookings[c.Ref]
		if b == nil {
			return missing
		}
		payment := domain.RentalPayment{Booking: c.Ref, Actor: c.Actor, Amount: c.Amount}
		if f := b.Pay(payment, r.Renters[b.Renter]); f != "" {
			return f
		}
		r.Payments[c.ID] = payment
		return ""
	}
	b := r.Bookings[c.ID]
	if b == nil {
		return missing
	}
	bill := b.Invoice
	if bill == nil {
		return domain.Conflict
	}
	if bill.Transferred {
		return ""
	}
	if bill.Owed() > 0 {
		return "balance"
	}
	if f := p.Fund(c.ID, bill.Total()); f != "" && f != duplicate {
		return f
	}
	bill.Transferred = true
	return ""
}
