// Package market owns uniform-price allocation, energy balancing and supplier debts.
package market

import "sort"

type Bid struct {
	Round, Supplier, Status string
	Volume, Price, Won      int
}

type Round struct {
	Unit, Buyer, Status, Auctioneer string
	First, Volume, Ceiling, Price   int
	Balance
}

type Bids map[string]*Bid

func (book Bids) Standing(round string) Bids {
	offers := Bids{}
	for id, b := range book {
		if b.Round == round && b.Status == "standing" {
			offers[id] = b
		}
	}
	return offers
}

func (offers Bids) Volume() int {
	total := 0
	for _, b := range offers {
		total += b.Volume
	}
	return total
}

func (offers Bids) Includes(supplier string) bool {
	for _, b := range offers {
		if b.Supplier == supplier {
			return true
		}
	}
	return false
}

// Clear requires sufficient standing volume. Only the marginal price level
// can be rationed. Higher levels keep their initial zero allocation.
func (r *Round) Clear(offers Bids, auctioneer string) {
	levels := map[int]Bids{}
	var prices []int
	for id, b := range offers {
		if levels[b.Price] == nil {
			levels[b.Price] = Bids{}
			prices = append(prices, b.Price)
		}
		levels[b.Price][id] = b
		b.Status = "rejected"
	}
	sort.Ints(prices)
	remaining := r.Volume
	for _, price := range prices {
		level := levels[price]
		available := level.Volume()
		take := min(remaining, available)
		level.divide(take, available)
		r.Price = price
		remaining -= take
		if remaining == 0 {
			break
		}
	}
	r.Status = "allocated"
	r.Auctioneer = auctioneer
}

// The common denominator allows exact comparison of the fractional parts.
func (level Bids) divide(quantity, total int) {
	unassigned := quantity
	ids := make([]string, 0, len(level))
	for id, b := range level {
		b.Won = quantity * b.Volume / total
		unassigned -= b.Won
		ids = append(ids, id)
	}
	if unassigned > 0 {
		sort.Slice(ids, func(i, j int) bool {
			a, b := ids[i], ids[j]
			x, y := quantity*level[a].Volume%total, quantity*level[b].Volume%total
			if x == y {
				return a < b
			}
			return x > y
		})
		for _, id := range ids[:unassigned] {
			level[id].Won++
		}
	}
	for _, b := range level {
		if b.Won != 0 {
			b.Status = "awarded"
		}
	}
}
