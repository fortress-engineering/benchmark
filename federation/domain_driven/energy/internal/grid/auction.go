package grid

import "sort"

// One round owns the standing offers, the uniform award price, the
// reconciliation and the obligations incurred for those awards.
type round struct {
	Unit, Buyer, Auctioneer, Status string
	First, Volume, Ceiling, Price   int
	Bids                            map[string]*bid
	Lines                           map[string]*line
	Balance                         balance
	Invoices                        map[string]*remittance
}

type bid struct {
	Supplier, Status   string
	Volume, Price, Won int
}

func positive(value int) bool { return value >= 1 && value <= 1_000_000 }

func (r *round) offer(id, supplier string, volume, price int) string {
	if r.Status != "bidding" {
		return "conflict"
	}
	if supplier == r.Buyer {
		return "separation"
	}
	for _, b := range r.Bids {
		if b.Status == "standing" && b.Supplier == supplier {
			return "duplicate"
		}
	}
	if !positive(volume) || !positive(price) {
		return "invalid"
	}
	if price > r.Ceiling {
		return "ceiling"
	}
	r.Bids[id] = &bid{Supplier: supplier, Status: "standing", Volume: volume, Price: price}
	return "ok"
}

func (b *bid) withdraw(actor string) string {
	if b.Status != "standing" {
		return "conflict"
	}
	if b.Supplier != actor {
		return "denied"
	}
	b.Status = "withdrawn"
	return "ok"
}

func (r *round) void(actor string) string {
	if r.Status != "bidding" {
		return "conflict"
	}
	if actor != r.Buyer {
		return "denied"
	}
	for _, b := range r.Bids {
		if b.Status == "standing" {
			b.Status = "rejected"
		}
	}
	r.Status = "cancelled"
	return "ok"
}

func (r *round) clear(actor string) string {
	if r.Status != "bidding" {
		return "conflict"
	}
	if actor == r.Buyer {
		return "separation"
	}
	levels := make(map[int][]string)
	available := 0
	var prices []int
	for id, b := range r.Bids {
		if b.Status != "standing" {
			continue
		}
		if b.Supplier == actor {
			return "separation"
		}
		if len(levels[b.Price]) == 0 {
			prices = append(prices, b.Price)
		}
		levels[b.Price] = append(levels[b.Price], id)
		available += b.Volume
	}
	if available < r.Volume {
		return "short"
	}
	sort.Ints(prices)
	remaining := r.Volume
	for _, price := range prices {
		ids := levels[price]
		if remaining > 0 {
			remaining -= r.fill(ids, remaining)
			r.Price = price
		}
		for _, id := range ids {
			b := r.Bids[id]
			if b.Won > 0 {
				b.Status = "awarded"
			} else {
				b.Status = "rejected"
			}
		}
	}
	r.Auctioneer = actor
	r.Status = "allocated"
	return "ok"
}

// A level has one denominator. Comparing raw remainders is exact, and
// the bid ID breaks ties independently of map iteration order.
func (r *round) fill(ids []string, wanted int) int {
	offered := 0
	for _, id := range ids {
		offered += r.Bids[id].Volume
	}
	quantity := min(wanted, offered)
	left := quantity
	remainder := make(map[string]int, len(ids))
	for _, id := range ids {
		b := r.Bids[id]
		product := b.Volume * quantity
		b.Won = product / offered
		remainder[id] = product % offered
		left -= b.Won
	}
	if left > 0 {
		sort.Slice(ids, func(i, j int) bool {
			a, b := ids[i], ids[j]
			if remainder[a] == remainder[b] {
				return a < b
			}
			return remainder[a] > remainder[b]
		})
		for _, id := range ids[:left] {
			r.Bids[id].Won++
		}
	}
	return quantity
}

type authorization interface {
	activeUnit(unit string) string
	sign(roundID, actor, mandate, unit string, quantity int) string
}

func (r *round) confirm(id, actor, mandate string, authority authorization) string {
	if r.Status != "allocated" {
		return "conflict"
	}
	if actor == r.Buyer || actor == r.Auctioneer {
		return "separation"
	}
	if code := authority.sign(id, actor, mandate, r.Unit, r.Volume); code != "ok" {
		return code
	}
	r.Status = "committed"
	return "ok"
}
