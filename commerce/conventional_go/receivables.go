package main

import "network/wire"

type receivable struct {
	Sale, Buyer, Biller, Status                       string
	Gross, Base, Due, PaidForeign, PaidBase, CashBase int
}

func (i *receivable) outstanding() int {
	return i.Base - i.PaidBase
}

func (s *salesState) handleReceivable(c wire.Command) wire.Result {
	i := s.Invoices[c.ID]
	if c.Op == "receivable" {
		if i == nil {
			return result("missing")
		}
		return row(c.ID, i.Sale, i.Buyer, i.Gross, i.Base, i.Due, i.PaidForeign, i.PaidBase, i.CashBase, i.Status)
	}
	if i != nil {
		return result("duplicate")
	}
	v := s.Sales[c.Ref]
	if v == nil {
		return result("missing")
	}
	if v.Status != "exported" {
		return result("conflict")
	}
	if v.Invoice != "" {
		return result("duplicate")
	}
	if c.Actor == v.Actor || c.Actor == v.Picker {
		return result("forbidden")
	}
	o := s.Offers[v.Offer]
	s.Invoices[c.ID] = &receivable{Sale: c.Ref, Buyer: o.Buyer, Biller: c.Actor, Status: "open", Gross: o.Gross, Base: o.Base, Due: s.Today + s.Buyers[o.Buyer].Terms}
	v.Invoice = c.ID
	return result("ok")
}

type customerAging struct {
	current, days1to30, days31to60, older int
}

func (a customerAging) pastDue() int {
	return a.days1to30 + a.days31to60 + a.older
}

func (s *salesState) age(buyerID string) customerAging {
	var a customerAging
	for _, i := range s.Invoices {
		if i.Buyer != buyerID || i.Status != "open" {
			continue
		}
		days := s.Today - i.Due
		switch {
		case days <= 0:
			a.current += i.outstanding()
		case days <= 30:
			a.days1to30 += i.outstanding()
		case days <= 60:
			a.days31to60 += i.outstanding()
		default:
			a.older += i.outstanding()
		}
	}
	return a
}
