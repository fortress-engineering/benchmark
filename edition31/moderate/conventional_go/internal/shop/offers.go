package shop

import "orders/internal/trade"

func (s *Store) offer(op string, w trade.Input) string {
	o, ok := s.Offers[w.Key]
	if op == "offer" {
		terms, known := s.Terms[w.Customer]
		if !known {
			return "missing"
		}
		order, found := s.Orders[w.ID]
		if !found {
			return "missing"
		}
		if order.Customer != w.Customer || order.Status != "shipped" {
			return "conflict"
		}
		if w.Key == "" {
			return "invalid"
		}
		if ok {
			return "duplicate"
		}
		if w.Amount < 1 || w.Amount > 1_000_000 || w.Day < s.Day || w.Day > 365000 || w.Rate < 0 || w.Rate > 5000 {
			return "invalid"
		}
		rate := s.exchange(w.Customer)
		if rate == 0 {
			return "missing"
		}
		net := w.Amount - basis(w.Amount, w.Rate)
		o = trade.Offer{Order: w.ID, Customer: w.Customer, Rate: rate, Until: w.Day, Net: net, Tax: basis(net, terms.TaxRate), Status: "quoted"}
		if s.Offers == nil {
			s.Offers = map[string]trade.Offer{}
		}
	} else {
		if op == "bill" && s.Day < s.ClosedThrough {
			return "closed"
		}
		if !ok {
			return "missing"
		}
		if o.Status != "quoted" {
			return "conflict"
		}
		if op == "revoke" {
			o.Status = "revoked"
		} else {
			if code := s.issue(w.Key, o); code != "ok" {
				return code
			}
			o.Status = "billed"
		}
	}
	s.Offers[w.Key] = o
	return "ok"
}

func (s *Store) issue(key string, o trade.Offer) string {
	if s.Day > o.Until {
		return "expired"
	}
	t := s.Terms[o.Customer]
	if t.Frozen || !s.Customers[o.Customer] {
		return "inactive"
	}
	if s.Orders[o.Order].Status != "shipped" {
		return "conflict"
	}
	for _, v := range s.Invoices {
		if v.Customer == o.Customer && v.Open > 0 && v.Due < s.Day {
			return "overdue"
		}
	}
	amount := o.Net + o.Tax
	if amount+s.outstanding(o.Customer) > t.Limit {
		return "capacity"
	}
	if s.Invoices == nil {
		s.Invoices = map[string]trade.Invoice{}
	}
	s.Invoices[key] = trade.Invoice{Customer: o.Customer, Open: amount, Due: s.Day + t.Days}
	gross, tax := convert(amount, o.Rate), convert(o.Tax, o.Rate)
	s.post(key, "bill", trade.Entry{Debtors: gross, Tax: -tax, Income: tax - gross})
	return "ok"
}
