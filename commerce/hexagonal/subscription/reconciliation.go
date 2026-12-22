package subscription

import "network/application"

func (r *Register) Export(id string, receipts Receipts) application.Status {
	i := r.Invoices[id]
	if i == nil {
		return application.Missing
	}
	if i.Status != "settled" {
		return application.Conflict
	}
	if i.Exported {
		return application.OK
	}
	if cash := i.Total - i.Credit; cash > 0 {
		if status := receipts.Fund(id, cash); status != application.OK {
			return status
		}
	}
	i.Exported = true
	return application.OK
}

type Report struct {
	Owner                                                         string
	Day, Cycles, Gross, Credit, Paid, PendingCash, Exported, Owed int
}

func (r *Register) SealBook(id, owner string) application.Status {
	if _, exists := r.Reports[id]; exists {
		return application.Duplicate
	}
	book := Report{Owner: owner, Day: r.Today}
	for _, i := range r.Invoices {
		if i.Owner != owner {
			continue
		}
		book.Cycles++
		book.Gross += i.Total
		book.Credit += i.Credit
		book.Paid += i.Paid
		book.Owed += i.Balance()
		if i.Exported {
			book.Exported += i.Paid
		} else {
			book.PendingCash += i.Paid
		}
	}
	r.Reports[id] = book
	return application.OK
}
