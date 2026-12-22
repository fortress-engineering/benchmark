package grid

type remittance struct {
	Bid, Status  string
	Amount, Paid int
	Payments     map[string]int
}

func (r *round) invoice(id, bidID, actor string, amount int) string {
	b := r.Bids[bidID]
	if b.Status != "awarded" || r.Status != "balanced" {
		return "conflict"
	}
	if b.Supplier != actor {
		return "denied"
	}
	if amount != b.Won*r.Price {
		return "mismatch"
	}
	for _, p := range r.Invoices {
		if p.Bid == bidID && p.Status != "void" {
			return "duplicate"
		}
	}
	r.Invoices[id] = &remittance{Bid: bidID, Status: "pending", Amount: amount, Payments: make(map[string]int)}
	return "ok"
}

func (r *round) reject(id, actor string) string {
	p := r.Invoices[id]
	if p.Status != "pending" {
		return "conflict"
	}
	if actor != r.Buyer {
		return "denied"
	}
	p.Status = "void"
	return "ok"
}

func (r *round) approve(id, actor string) string {
	p := r.Invoices[id]
	if p.Status != "pending" {
		return "conflict"
	}
	if actor == r.Bids[p.Bid].Supplier || actor == r.Buyer || actor == r.Auctioneer {
		return "separation"
	}
	p.Status = "approved"
	return "ok"
}

func (p *remittance) apply(wireID string, principal int) string {
	if principal > p.Amount-p.Paid {
		return "excess"
	}
	p.Payments[wireID] = principal
	p.Paid += principal
	p.Status = "partial"
	if p.Paid == p.Amount {
		p.Status = "paid"
	}
	return "ok"
}

func (r *round) close() string {
	if r.Status != "balanced" {
		return "conflict"
	}
	paid := make(map[string]bool)
	for _, p := range r.Invoices {
		if p.Status == "paid" {
			paid[p.Bid] = true
		}
	}
	for id, b := range r.Bids {
		if b.Status == "awarded" && !paid[id] {
			return "incomplete"
		}
	}
	r.Status = "closed"
	return "ok"
}
