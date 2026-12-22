package ledger

import (
	"network/wire"
	"sort"
)

type weights map[string]int

func (b *books) weight(c wire.Command) wire.Result {
	if b.WeightIDs[c.ID] {
		return result("duplicate")
	}
	if code := b.checkPosting(c.Key); code != "" {
		return result(code)
	}
	template := b.Templates[c.Ref]
	if template[c.Key] != 0 {
		return result("duplicate")
	}
	if c.Units < 1 || c.Units > 10000 {
		return result("invalid")
	}
	if len(template) >= 16 {
		return result("limit")
	}
	if template == nil {
		template = make(weights)
		b.Templates[c.Ref] = template
	}
	template[c.Key] = c.Units
	b.WeightIDs[c.ID] = true
	return result("ok")
}

// Each product is bounded by 10^12 cents times 10^4 units.
// Rank integer remainders before restoring the sign.
func (w weights) allocate(amount int) (map[string]int, []string) {
	total := 0
	accounts := make([]string, 0, len(w))
	for id, units := range w {
		accounts = append(accounts, id)
		total += units
	}
	magnitude := amount
	if magnitude < 0 {
		magnitude = -magnitude
	}
	shares := make(map[string]int, len(w))
	remainder := make(map[string]int, len(w))
	left := magnitude
	for id, units := range w {
		product := magnitude * units
		shares[id], remainder[id] = product/total, product%total
		left -= shares[id]
	}
	sort.Slice(accounts, func(i, j int) bool {
		x, y := accounts[i], accounts[j]
		if remainder[x] == remainder[y] {
			return x < y
		}
		return remainder[x] > remainder[y]
	})
	for _, id := range accounts[:left] {
		shares[id]++
	}
	for id, value := range shares {
		if value == 0 {
			return nil, nil
		}
		if amount < 0 {
			shares[id] = -value
		}
	}
	return shares, accounts
}

func (b *books) distribute(c wire.Command) wire.Result {
	if b.Distributions[c.ID] != nil {
		return result("duplicate")
	}
	j := b.Journals[c.Ref]
	if j == nil {
		return result("missing")
	}
	if j.Status != "draft" {
		return result("conflict")
	}
	template := b.Templates[c.Key]
	if template == nil {
		return result("missing")
	}
	if len(template) < 2 || !validSigned(c.Amount) {
		return result("invalid")
	}
	shares, accounts := template.allocate(c.Amount)
	if shares == nil {
		return result("dust")
	}
	if len(j.Lines)+len(accounts) > maxLines {
		return result("limit")
	}
	for _, id := range accounts {
		b.appendLine("D~"+c.ID+"~"+id, c.Ref, id, shares[id])
	}
	b.Distributions[c.ID] = shares
	return result("ok")
}
