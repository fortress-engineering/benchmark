package energy

import (
	"sort"

	"network/wire"
)

type candidate struct {
	id        string
	offer     *bid
	remainder int64
}

func (s *market) clear(id, actor string, r *round) wire.Result {
	if actor == r.Buyer {
		return result("separation")
	}
	levels := map[int64][]candidate{}
	var prices []int64
	var volume int64
	for key, b := range s.Bids {
		if b.Round != id || b.Status != "standing" {
			continue
		}
		if b.Supplier == actor {
			return result("separation")
		}
		if levels[b.Price] == nil {
			prices = append(prices, b.Price)
		}
		levels[b.Price] = append(levels[b.Price], candidate{id: key, offer: b})
		volume += b.Volume
	}
	if volume < r.Volume {
		return result("short")
	}

	sort.Slice(prices, func(i, j int) bool { return prices[i] < prices[j] })
	needed := r.Volume
	for _, price := range prices {
		if needed > 0 {
			r.Price = price
		}
		needed -= fill(levels[price], needed)
	}
	r.Auctioneer, r.Status = actor, "allocated"
	return result("ok")
}

// All fractional shares at a price have the same denominator. Compare
// their integer remainders directly, breaking ties by ASCII bid ID.
func fill(level []candidate, needed int64) int64 {
	var offered int64
	for _, c := range level {
		offered += c.offer.Volume
	}
	target := min(offered, needed)
	left := target
	for i, c := range level {
		numerator := target * c.offer.Volume
		c.offer.Won = numerator / offered
		level[i].remainder = numerator % offered
		left -= c.offer.Won
	}
	if left > 0 {
		sort.Slice(level, func(i, j int) bool {
			a, b := level[i], level[j]
			if a.remainder != b.remainder {
				return a.remainder > b.remainder
			}
			return a.id < b.id
		})
		for _, c := range level[:left] {
			c.offer.Won++
		}
	}
	for _, c := range level {
		c.offer.Status = "rejected"
		if c.offer.Won > 0 {
			c.offer.Status = "awarded"
		}
	}
	return target
}
