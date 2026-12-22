package journals

import (
	"network/accounting"
	"network/decision"
	"sort"
)

type Template map[string]int
type Templates struct {
	WeightIDs map[string]bool
	Weights   map[string]Template
}

func NewTemplates() Templates {
	return Templates{WeightIDs: map[string]bool{}, Weights: map[string]Template{}}
}

func (t Templates) Add(id, ref, key string, units int, chart accounting.Chart) decision.Code {
	if t.WeightIDs[id] {
		return decision.Duplicate
	}
	if d := chart[key].Posting(); d != decision.OK {
		return d
	}
	weights := t.Weights[ref]
	if weights[key] != 0 {
		return decision.Duplicate
	}
	if units < 1 || units > 10000 {
		return decision.Invalid
	}
	if len(weights) >= 16 {
		return "limit"
	}
	if weights == nil {
		weights = Template{}
		t.Weights[ref] = weights
	}
	weights[key] = units
	t.WeightIDs[id] = true
	return decision.OK
}

// Rank the exact remainders before applying the sign.
func (t Template) Allocate(amount int) (map[string]int, decision.Code) {
	if t == nil {
		return nil, decision.Missing
	}
	if len(t) < 2 || !signed(amount) {
		return nil, decision.Invalid
	}
	sign := 1
	if amount < 0 {
		amount, sign = -amount, -1
	}
	total := 0
	for _, weight := range t {
		total += weight
	}
	shares := map[string]int{}
	remainder := map[string]int{}
	var order []string
	left := amount
	for account, weight := range t {
		product := amount * weight
		shares[account] = product / total
		left -= shares[account]
		remainder[account] = product % total
		order = append(order, account)
	}
	sort.Slice(order, func(i, j int) bool {
		a, b := order[i], order[j]
		if remainder[a] == remainder[b] {
			return a < b
		}
		return remainder[a] > remainder[b]
	})
	for i, account := range order {
		if i < left {
			shares[account]++
		}
		if shares[account] == 0 {
			return nil, "dust"
		}
		shares[account] *= sign
	}
	return shares, decision.OK
}

func (r Register) Distribute(id, ref string, t Template, amount int) decision.Code {
	if r.Splits[id] != nil {
		return decision.Duplicate
	}
	j := r.Entries[ref]
	if d := j.require("draft"); d != decision.OK {
		return d
	}
	shares, d := t.Allocate(amount)
	if d != decision.OK {
		return d
	}
	if len(j.Lines)+len(shares) > lineLimit {
		return "limit"
	}
	for account, n := range shares {
		r.addLine("D~"+id+"~"+account, ref, account, n)
	}
	r.Splits[id] = shares
	return decision.OK
}
