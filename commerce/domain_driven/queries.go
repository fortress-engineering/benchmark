package main

import (
	"fmt"
	"network/decision"
	"network/wire"
	"strconv"
)

func (m business) read(c wire.Command) (wire.Result, bool) {
	id := c.ID
	switch c.Op {
	case "entitlement":
		if e := m.Returns.Orders[id]; e != nil {
			return row(id, "%s:%d:%d:%d:%d", e.SKU, e.Units, e.Remaining(), e.Gross, e.Tax), true
		}
	case "return":
		if r := m.Returns.Claims[id]; r != nil {
			result := row(id, "%s:%s:%d:%d:%d:%s", r.Order, r.Site, r.Units, r.Gross, r.Tax, r.Status)
			if c.Version != 1 {
				result.Rows[id] += fmt.Sprintf(":%s:%s:%s:%s", optional(r.Disposition), r.Requester, optional(r.Inspector), optional(r.Approver))
			}
			return result, true
		}
	case "shipment":
		if l := m.Shipping.Labels[id]; l != nil {
			return row(id, "%s:%s:%s", l.Return, l.Actor, l.Status), true
		}
	case "balance":
		a := m.Account
		return row("cash", "%d:%d:%d:%d:%d:%d", a.Cash, a.Reserved, a.Available(), a.PostedGross, a.PostedTax, m.Books.Period), true
	case "payment":
		if t := m.Account.Transfers[id]; t != nil {
			result := row(id, "%s:%s:%d:%d:%s", t.Kind(), optional(t.Return), t.Amount, t.Tax, t.Status)
			if c.Version != 1 {
				result.Rows[id] += fmt.Sprintf(":%s:%s:%d:%d", t.Originator, optional(t.Approver), t.Posted, t.Reversed)
			}
			return result, true
		}
	case "line":
		if l := m.Books.Lines[id]; l != nil {
			return row(id, "%s:%d:%s:%s:%s:%d:%d", l.Ref, l.Amount, l.Status, l.Uploader, optional(l.Resolver), l.Correction, l.Period), true
		}
	case "amendment":
		if a, ok := m.Books.Amendments[id]; ok {
			return row(id, "%s:%d:%d:%s:%d", a.Ref, a.OriginalPeriod, a.Amount, a.Actor, a.BookingPeriod), true
		}
	case "book":
		if b, ok := m.Books.Closed[c.Day]; ok {
			key := strconv.Itoa(c.Day)
			result := row(key, "%d:%d:%d:%d", b.Gross, b.Tax, b.Cash, b.Reserved)
			if c.Version != 1 {
				result.Rows[key] += ":" + strconv.Itoa(b.Delta)
			}
			return result, true
		}
	default:
		return wire.Result{}, false
	}
	return answer(decision.Missing), true
}
