package main

import (
	"fmt"
	"network/decision"
	"network/metering"
	"network/wire"
)

func (s subscriptions) read(c wire.Command) (wire.Result, bool) {
	id := c.ID
	r, a := s.Register, s.Accounts
	switch c.Op {
	case "price", "estimate":
		var p metering.Price
		var d decision.Code
		if c.Op == "price" {
			p, d = r.Catalog.Plans[id].Price(c.Units)
		} else {
			p, d = r.Estimate(id)
		}
		if d != decision.OK {
			return answer(d), true
		}
		return row(id, "%d:%d:%d:%d:%d:%d", p.Flat, p.IncludedUsed, p.Excess, p.Variable, p.Tax, p.Total), true
	case "contract":
		if v := r.Contracts[id]; v != nil {
			stop := 0
			if v.Stop {
				stop = 1
			}
			base := fmt.Sprintf("%s:%s:%s:%s:%s:%s:%d:%d", v.Device, v.Order, v.Owner, v.Status, v.Plan, optional(v.Next), stop, v.Number)
			if c.Version == 1 {
				return row(id, "%s", base), true
			}
			return row(id, "%s:%d:%d", base, v.Start, v.End), true
		}
	case "reading":
		if e := r.Readings[id]; e != nil {
			return row(id, "%s:%d:%d:%d:%d", e.Contract, e.Cycle, e.Day, e.Original, e.Adjusted), true
		}
	case "invoice":
		if i := a.Invoices[id]; i != nil {
			base := fmt.Sprintf("%s:%d:%d:%d:%d:%d:%d", i.Contract, i.Number, i.Start, i.End, i.Units, i.Price.Total, i.Due)
			if c.Version == 1 {
				return row(id, "%s", base), true
			}
			return row(id, "%s:%d:%d:%d:%s", base, i.Paid, i.Credit, i.Balance(), i.Status), true
		}
	case "wallet":
		w := a.Wallet(c.Actor, s.Today)
		return row(c.Actor, "%d:%d:%d:%d:%d", w.Deposited, w.Applied, w.Deposited-w.Applied, w.Owed, w.Overdue), true
	case "decision":
		if d := a.Disputes[id]; d != nil {
			return row(id, "%s:%s:%d:%s:%d:%s", d.Invoice, d.Owner, d.Requested, d.Status, d.Credit, optional(d.Resolver)), true
		}
	case "earned":
		e, d := a.Invoices[id].Earned(c.Day, s.Today)
		if d != decision.OK {
			return answer(d), true
		}
		return row(id, "%d:%d:%d:%d:%d", e.Flat, e.Variable, e.Tax, e.Credit, e.Net()), true
	case "report":
		if b, ok := a.Reports[id]; ok {
			base := fmt.Sprintf("%s:%d:%d:%d:%d:%d", b.Owner, b.Day, b.Cycles, b.Gross, b.Credit, b.Paid)
			if c.Version == 1 {
				return row(id, "%s", base), true
			}
			return row(id, "%s:%d:%d:%d", base, b.PendingCash, b.Exported, b.Owed), true
		}
	default:
		return wire.Result{}, false
	}
	return answer(decision.Missing), true
}
