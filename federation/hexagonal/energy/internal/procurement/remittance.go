package procurement

type Transfer struct {
	Principal int64
	Final     bool
}
type Treasury interface {
	Transfer(id string) (Transfer, string)
}

type Invoice struct {
	Bid, Status  string
	Amount, Paid int64
	Evidence     map[string]int64
}

func (s *Market) Invoice(id, bid, actor string, amount int64) string {
	if s.Invoices[id] != nil {
		return "duplicate"
	}
	b := s.Bids[bid]
	if b == nil {
		return "missing"
	}
	r := s.Rounds[b.Round]
	if b.Status != "awarded" || r.Status != "balanced" {
		return "conflict"
	}
	if b.Supplier != actor {
		return "denied"
	}
	if amount != b.Won*r.Price {
		return "mismatch"
	}
	for _, v := range s.Invoices {
		if v.Bid == bid && v.Status != "void" {
			return "duplicate"
		}
	}
	s.Invoices[id] = &Invoice{Bid: bid, Amount: amount, Status: "pending", Evidence: map[string]int64{}}
	return ""
}

func (s *Market) pending(id string) (*Invoice, string) {
	v := s.Invoices[id]
	if v == nil {
		return nil, "missing"
	}
	if v.Status != "pending" {
		return nil, "conflict"
	}
	return v, ""
}

func (s *Market) Reject(id, actor string) string {
	v, err := s.pending(id)
	if err != "" {
		return err
	}
	if actor != s.Rounds[s.Bids[v.Bid].Round].Buyer {
		return "denied"
	}
	v.Status = "void"
	return ""
}

func (s *Market) Approve(id, actor string) string {
	v, err := s.pending(id)
	if err != "" {
		return err
	}
	b := s.Bids[v.Bid]
	r := s.Rounds[b.Round]
	if actor == b.Supplier || actor == r.Buyer || actor == r.Auctioneer {
		return "separation"
	}
	v.Status = "approved"
	return ""
}

func (s *Market) Settle(bank Treasury, id, wire string) string {
	v := s.Invoices[id]
	if v == nil {
		return "missing"
	}
	if v.Status != "approved" && v.Status != "partial" {
		return "conflict"
	}
	for _, other := range s.Invoices {
		if _, used := other.Evidence[wire]; used {
			return "duplicate"
		}
	}
	transfer, err := bank.Transfer(wire)
	if err != "" {
		return err
	}
	if !transfer.Final {
		return "waiting"
	}
	if transfer.Principal > v.Amount-v.Paid {
		return "excess"
	}
	v.Evidence[wire] = transfer.Principal
	v.Paid += transfer.Principal
	v.Status = "partial"
	if v.Paid == v.Amount {
		v.Status = "paid"
	}
	return ""
}

func (s *Market) Close(id string) string {
	r, err := s.round(id, "balanced")
	if err != "" {
		return err
	}
	paid := map[string]bool{}
	for _, v := range s.Invoices {
		if v.Status == "paid" {
			paid[v.Bid] = true
		}
	}
	for key, b := range s.Bids {
		if b.Round == id && b.Status == "awarded" && !paid[key] {
			return "incomplete"
		}
	}
	r.Status = "closed"
	return ""
}

type Payment struct {
	Volume, Amount int64
}

func (s *Market) Report(id string) (map[string]Payment, string) {
	r, err := s.round(id, "closed")
	if err != "" {
		return nil, err
	}
	report := map[string]Payment{}
	for _, b := range s.Bids {
		if b.Round == id && b.Status == "awarded" {
			report[b.Supplier] = Payment{b.Won, b.Won * r.Price}
		}
	}
	return report, ""
}
