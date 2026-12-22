package books

import "sort"

// allocate uses original stand-alone prices even on a retrospective credit.
// Stage all shares until the last cent and the minimum check have succeeded.
func (l *Ledger) allocate(agreement string, consideration int64) string {
	type share struct {
		id                string
		amount, remainder int64
	}
	var shares []share
	var total int64
	for id, line := range l.Lines {
		if line.Agreement == agreement && (line.Status == "planned" || line.inService()) {
			shares = append(shares, share{id: id})
			total += line.Price
		}
	}
	if len(shares) == 0 {
		return "empty"
	}
	left := consideration
	for i, s := range shares {
		product := consideration * l.Lines[s.id].Price
		shares[i].amount = product / total
		shares[i].remainder = product % total
		left -= shares[i].amount
	}
	sort.Slice(shares, func(i, j int) bool {
		if shares[i].remainder == shares[j].remainder {
			return shares[i].id < shares[j].id
		}
		return shares[i].remainder > shares[j].remainder
	})
	for i := range shares {
		if int64(i) < left {
			shares[i].amount++
		}
		if shares[i].amount == 0 {
			return "small"
		}
	}
	for _, s := range shares {
		l.Lines[s.id].Allocation = s.amount
	}
	return ""
}

func (l *Ledger) Migrate() string {
	if l.Schema != 1 {
		return "conflict"
	}
	for _, price := range l.Prices {
		price.Current = price.Original
		price.Revision = 1
	}
	l.Schema = 2
	return ""
}

func (l *Ledger) Propose(id, agreement, actor string, amount int64) string {
	if l.Schema < 2 {
		return "upgrade"
	}
	if l.Proposals[id] != nil {
		return "duplicate"
	}
	a := l.Agreements[agreement]
	if a == nil {
		return "missing"
	}
	if a.Status != "active" {
		return "conflict"
	}
	if actor == l.Books[a.Book].Controller {
		return "separation"
	}
	price := l.Prices[agreement]
	if amount <= 0 || amount >= price.Current {
		return "invalid"
	}
	l.Proposals[id] = &Proposal{agreement, actor, amount, price.Revision, "proposed"}
	return ""
}

func (l *Ledger) Decide(id, actor string, apply bool) string {
	if l.Schema < 2 {
		return "upgrade"
	}
	proposal := l.Proposals[id]
	if proposal == nil {
		return "missing"
	}
	if proposal.Status != "proposed" {
		return "conflict"
	}
	if apply && l.OpenCut != "" {
		return "pending"
	}
	a := l.Agreements[proposal.Agreement]
	if l.Books[a.Book].Controller != actor {
		return "denied"
	}
	if !apply {
		proposal.Status = "rejected"
		return ""
	}
	price := l.Prices[proposal.Agreement]
	if price.Revision != proposal.Revision {
		return "stale"
	}
	if failure := l.allocate(proposal.Agreement, proposal.Amount); failure != "" {
		return failure
	}
	price.Current = proposal.Amount
	price.Revision++
	proposal.Status = "applied"
	return ""
}
