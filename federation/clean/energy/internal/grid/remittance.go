package grid

import "network/group/energy/internal/market"

func (s Service) Invoice(id, bid, actor string, amount int) string {
	if s.Store.Invoices[id] != nil {
		return "duplicate"
	}
	b := s.Store.Bids[bid]
	if b == nil {
		return "missing"
	}
	r := s.Store.Rounds[b.Round]
	if b.Status != "awarded" || r.Status != "balanced" {
		return "conflict"
	}
	if actor != b.Supplier {
		return "denied"
	}
	if amount != b.Won*r.Price {
		return "mismatch"
	}
	for _, i := range s.Store.Invoices {
		if i.Bid == bid && i.Status != "void" {
			return "duplicate"
		}
	}
	s.Store.Invoices[id] = &market.Invoice{Bid: bid, Amount: amount, Status: "pending", Evidence: map[string]int{}}
	return ""
}

func (s Service) Reject(id, actor string) string {
	i := s.Store.Invoices[id]
	if i == nil {
		return "missing"
	}
	if i.Status != "pending" {
		return "conflict"
	}
	if actor != s.Store.Rounds[s.Store.Bids[i.Bid].Round].Buyer {
		return "denied"
	}
	i.Status = "void"
	return ""
}

func (s Service) Approve(id, actor string) string {
	i := s.Store.Invoices[id]
	if i == nil {
		return "missing"
	}
	if i.Status != "pending" {
		return "conflict"
	}
	b := s.Store.Bids[i.Bid]
	r := s.Store.Rounds[b.Round]
	if actor == b.Supplier || actor == r.Buyer || actor == r.Auctioneer {
		return "separation"
	}
	i.Status = "approved"
	return ""
}

func (s Service) Settle(id, wire string) string {
	i := s.Store.Invoices[id]
	if i == nil {
		return "missing"
	}
	if i.Status != "approved" && i.Status != "partial" {
		return "conflict"
	}
	for _, other := range s.Store.Invoices {
		if _, used := other.Evidence[wire]; used {
			return "duplicate"
		}
	}
	t, code := s.Treasury.Wire(wire)
	if code != "" {
		return code
	}
	if t.Status != "final" {
		return "waiting"
	}
	if t.Principal > i.Amount-i.Paid {
		return "excess"
	}
	i.Apply(wire, t.Principal)
	return ""
}

func (s Service) Close(id string) string {
	r, code := s.round(id, "balanced")
	if code != "" {
		return code
	}
	if _, complete := s.Store.Payments(id); !complete {
		return "incomplete"
	}
	r.Status = "closed"
	return ""
}

func (s Service) Report(id string) (map[string]market.Payment, string) {
	if _, code := s.round(id, "closed"); code != "" {
		return nil, code
	}
	payments, _ := s.Store.Payments(id)
	return payments, ""
}
