package ledger

import (
	"sort"

	"network/application"
)

func (b *Books) Weight(id, template, account string, units int) application.Status {
	if b.WeightIDs[id] {
		return application.Duplicate
	}
	if s := b.posting(account); s != application.OK {
		return s
	}
	weights := b.Templates[template]
	if weights[account] != 0 {
		return application.Duplicate
	}
	if units < 1 || units > 10000 {
		return application.Invalid
	}
	if len(weights) >= 16 {
		return "limit"
	}
	if weights == nil {
		weights = make(map[string]int)
		b.Templates[template] = weights
	}
	weights[account] = units
	b.WeightIDs[id] = true
	return application.OK
}

// Allocate magnitude first so that distributing a credit is exactly
// symmetric with distributing the corresponding debit.
func allocate(weights map[string]int, amount int) (map[string]int, application.Status) {
	sign := 1
	if amount < 0 {
		amount, sign = -amount, -1
	}
	total := 0
	for _, w := range weights {
		total += w
	}
	type remainder struct {
		account string
		value   int
	}
	rank := make([]remainder, 0, len(weights))
	shares := make(map[string]int)
	left := amount
	for a, w := range weights {
		product := amount * w
		shares[a] = product / total
		left -= shares[a]
		rank = append(rank, remainder{a, product % total})
	}
	sort.Slice(rank, func(i, j int) bool {
		if rank[i].value != rank[j].value {
			return rank[i].value > rank[j].value
		}
		return rank[i].account < rank[j].account
	})
	for _, r := range rank[:left] {
		shares[r.account]++
	}
	for a, v := range shares {
		if v == 0 {
			return nil, "dust"
		}
		shares[a] = sign * v
	}
	return shares, application.OK
}

func (b *Books) Distribute(id, journal, template string, amount int) application.Status {
	if b.Distributions[id] != nil {
		return application.Duplicate
	}
	j := b.Journals[journal]
	if j == nil {
		return application.Missing
	}
	if j.Status != "draft" {
		return application.Conflict
	}
	weights := b.Templates[template]
	if weights == nil {
		return application.Missing
	}
	if len(weights) < 2 || !signed(amount) {
		return application.Invalid
	}
	shares, s := allocate(weights, amount)
	if s != application.OK {
		return s
	}
	if len(j.Lines)+len(shares) > lineLimit {
		return "limit"
	}
	b.Distributions[id] = shares
	for a, v := range shares {
		b.appendLine("D~"+id+"~"+a, journal, a, v)
	}
	return application.OK
}
