package subscription

import "network/wire"

func (i *invoice) export(id string, call wire.Call) wire.Result {
	if i.balance() != 0 {
		return result("conflict")
	}
	if i.Exported {
		return result("ok")
	}
	if amount := i.Charges.Total - i.Credit; amount > 0 {
		r := contact(call, "merchant", wire.Command{Op: "fund", ID: "U~" + id, Amount: amount})
		if r.Code != "ok" && r.Code != "duplicate" {
			return r
		}
	}
	i.Exported = true
	return result("ok")
}

type report struct {
	Owner                                                         string
	Day, Cycles, Gross, Credit, Paid, PendingCash, Exported, Owed int
}

func (s *state) reconcile(c wire.Command) wire.Result {
	b, exists := s.Reports[c.ID]
	if c.Op == "report" {
		if !exists {
			return result("missing")
		}
		fields := []any{b.Owner, b.Day, b.Cycles, b.Gross, b.Credit, b.Paid}
		if c.Version != 1 {
			fields = append(fields, b.PendingCash, b.Exported, b.Owed)
		}
		return row(c.ID, fields...)
	}
	if exists {
		return result("duplicate")
	}
	b.Owner = c.Actor
	b.Day = s.Today
	for _, i := range s.Invoices {
		if i.Owner != c.Actor {
			continue
		}
		b.Cycles++
		b.Gross += i.Charges.Total
		b.Credit += i.Credit
		b.Paid += i.Paid
		b.Owed += i.balance()
		if i.Exported {
			b.Exported += i.Paid
		} else {
			b.PendingCash += i.Paid
		}
	}
	s.Reports[c.ID] = b
	return result("ok")
}
