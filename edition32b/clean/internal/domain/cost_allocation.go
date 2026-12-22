package domain

import "sort"

type Weights map[string]int

func (w Weights) Validate(account string, units int) Fault {
	if w[account] != 0 {
		return "duplicate"
	}
	if units < 1 || units > 10000 {
		return Invalid
	}
	if len(w) >= 16 {
		return "limit"
	}
	return ""
}

func validLineAmount(n int) bool {
	return n != 0 && n >= -maxCents && n <= maxCents
}

// Split awards spare cents by largest remainder before restoring the sign.
func (w Weights) Split(amount int) (map[string]int, Fault) {
	if len(w) < 2 || !validLineAmount(amount) {
		return nil, Invalid
	}
	sign := 1
	if amount < 0 {
		sign, amount = -1, -amount
	}
	total := 0
	for _, units := range w {
		total += units
	}
	type fraction struct {
		account   string
		remainder int
	}
	order := make([]fraction, 0, len(w))
	shares := make(map[string]int)
	left := amount
	for account, units := range w {
		product := amount * units
		shares[account] = product / total
		left -= shares[account]
		order = append(order, fraction{account, product % total})
	}
	sort.Slice(order, func(i, j int) bool {
		a, b := order[i], order[j]
		if a.remainder == b.remainder {
			return a.account < b.account
		}
		return a.remainder > b.remainder
	})
	for _, part := range order[:left] {
		shares[part.account]++
	}
	for id, n := range shares {
		if n == 0 {
			return nil, "dust"
		}
		shares[id] = n * sign
	}
	return shares, ""
}
