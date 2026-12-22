package host

import (
	"network/application"
	"network/subscription"
	"network/wire"
)

func subscriptionView(r *subscription.Register, c wire.Command) wire.Result {
	id := c.ID
	switch c.Op {
	case "price", "estimate":
		var p subscription.Price
		var status application.Status
		if c.Op == "price" {
			p, status = r.Price(id, c.Units)
		} else {
			p, status = r.Estimate(id)
		}
		if status != application.OK {
			return reply(status)
		}
		return row(id, p.Flat, p.IncludedUsed, p.Excess, p.Variable, p.Tax, p.Total)
	case "contract":
		if v := r.Contracts[id]; v != nil {
			stop := 0
			if v.Stop {
				stop = 1
			}
			fields := []any{v.Device, v.Order, v.Owner, v.Status, v.Plan, v.Next, stop, v.Cycle}
			if c.Version != 1 {
				fields = append(fields, v.Start, v.End)
			}
			return row(id, fields...)
		}
	case "reading":
		if e := r.Events[id]; e != nil {
			return row(id, e.Contract, e.Cycle, e.Day, e.Original, e.Adjusted)
		}
	case "invoice":
		if i := r.Invoices[id]; i != nil {
			fields := []any{i.Contract, i.Cycle, i.Start, i.End, i.Units, i.Total, i.Due}
			if c.Version != 1 {
				fields = append(fields, i.Paid, i.Credit, i.Balance(), i.Status)
			}
			return row(id, fields...)
		}
	case "wallet":
		w := r.Wallet(c.Actor)
		return row(c.Actor, w.Deposited, w.Applied, w.Available(), w.Owed, w.Overdue)
	case "decision":
		if d := r.Disputes[id]; d != nil {
			return row(id, d.Invoice, d.Owner, d.Requested, d.Status, d.Credit, d.Resolver)
		}
	case "earned":
		e, status := r.Earned(id, c.Day)
		if status != application.OK {
			return reply(status)
		}
		return row(id, e.Flat, e.Variable, e.Tax, e.Credit, e.Net())
	case "report":
		if book, ok := r.Reports[id]; ok {
			fields := []any{book.Owner, book.Day, book.Cycles, book.Gross, book.Credit, book.Paid}
			if c.Version != 1 {
				fields = append(fields, book.PendingCash, book.Exported, book.Owed)
			}
			return row(id, fields...)
		}
	}
	return reply(application.Missing)
}
