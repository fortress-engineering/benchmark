package host

import (
	"strconv"

	"network/application"
	"network/merchant"
	"network/wire"
)

func project(m *merchant.Register, c wire.Command) wire.Result {
	switch c.Op {
	case "entitlement":
		if o := m.Orders[c.ID]; o != nil {
			return row(c.ID, o.SKU, o.Units, o.Units-o.Allocated, o.Amount, o.Tax)
		}
	case "return":
		if r := m.Returns[c.ID]; r != nil {
			fields := []any{r.Ref, r.Site, r.Units, r.Gross, r.Tax, r.Status}
			if c.Version != 1 {
				fields = append(fields, r.Disposition, r.Requester, r.Inspector, r.Approver)
			}
			return row(c.ID, fields...)
		}
	case "balance":
		return row("cash", m.Cash, m.Reserved, m.Available(), m.PostedGross, m.PostedTax, m.Period)
	case "payment":
		if t := m.Transfers[c.ID]; t != nil {
			fields := []any{t.Kind, t.Ref, t.Amount, t.Tax, t.Status}
			if c.Version != 1 {
				fields = append(fields, t.Originator, t.Approver, t.Posted, t.Reversed)
			}
			return row(c.ID, fields...)
		}
	case "line":
		if l := m.Lines[c.ID]; l != nil {
			return row(c.ID, l.Ref, l.Amount, l.Status, l.Uploader, l.Resolver, l.Correction, l.Period)
		}
	case "amendment":
		if a, ok := m.Amendments[c.ID]; ok {
			return row(c.ID, a.Ref, a.OriginalPeriod, a.Amount, a.Actor, a.BookingPeriod)
		}
	case "book":
		if b, ok := m.Books[c.Day]; ok {
			fields := []any{b.PostedGross, b.PostedTax, b.Cash, b.Reserved}
			if c.Version != 1 {
				fields = append(fields, b.Delta)
			}
			return row(strconv.Itoa(c.Day), fields...)
		}
	case "shipment":
		if s := m.Shipments[c.ID]; s != nil {
			return row(c.ID, s.Ref, s.Actor, s.Status)
		}
	}
	return reply(application.Missing)
}
