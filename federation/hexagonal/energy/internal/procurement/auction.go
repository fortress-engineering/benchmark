// Package procurement owns power auctions, balancing and supplier payment.
package procurement

import "sort"

type Units interface {
	Active(unit string) (bool, string)
}

type Mandates interface {
	Authorize(round, actor, mandate, unit string, quantity int64) string
}

type Market struct {
	Rounds   map[string]*Round
	Bids     map[string]*Bid
	Lines    map[string]*Line
	Invoices map[string]*Invoice
}

func New() *Market {
	return &Market{map[string]*Round{}, map[string]*Bid{}, map[string]*Line{}, map[string]*Invoice{}}
}

type Round struct {
	Unit, Buyer, Status, Auctioneer string
	First                           int
	Volume, Ceiling, Price          int64
	Settlement                      Balance
}

type Bid struct {
	Round, Supplier, Status string
	Volume, Price, Won      int64
}

func (s *Market) round(id, status string) (*Round, string) {
	r := s.Rounds[id]
	if r == nil {
		return nil, "missing"
	}
	if r.Status != status {
		return nil, "conflict"
	}
	return r, ""
}

func valid(n int64) bool { return n >= 1 && n <= 1000000 }

func (s *Market) Invite(units Units, id, unit, buyer string, first int, volume, ceiling int64) string {
	if s.Rounds[id] != nil {
		return "duplicate"
	}
	if !valid(int64(first)) || !valid(volume) || !valid(ceiling) {
		return "invalid"
	}
	active, err := units.Active(unit)
	if err != "" {
		return err
	}
	if !active {
		return "conflict"
	}
	s.Rounds[id] = &Round{Unit: unit, First: first, Buyer: buyer, Volume: volume, Ceiling: ceiling, Status: "bidding"}
	return ""
}

func (s *Market) Offer(id, round, supplier string, volume, price int64) string {
	if s.Bids[id] != nil {
		return "duplicate"
	}
	r, err := s.round(round, "bidding")
	if err != "" {
		return err
	}
	if supplier == r.Buyer {
		return "separation"
	}
	for _, b := range s.Bids {
		if b.Round == round && b.Status == "standing" && b.Supplier == supplier {
			return "duplicate"
		}
	}
	if !valid(volume) || !valid(price) {
		return "invalid"
	}
	if price > r.Ceiling {
		return "ceiling"
	}
	s.Bids[id] = &Bid{Round: round, Supplier: supplier, Volume: volume, Price: price, Status: "standing"}
	return ""
}

func (s *Market) Withdraw(id, actor string) string {
	b := s.Bids[id]
	if b == nil {
		return "missing"
	}
	if b.Status != "standing" {
		return "conflict"
	}
	if b.Supplier != actor {
		return "denied"
	}
	b.Status = "withdrawn"
	return ""
}

func (s *Market) Void(id, actor string) string {
	r, err := s.round(id, "bidding")
	if err != "" {
		return err
	}
	if r.Buyer != actor {
		return "denied"
	}
	r.Status = "cancelled"
	for _, b := range s.Bids {
		if b.Round == id && b.Status == "standing" {
			b.Status = "rejected"
		}
	}
	return ""
}

type offer struct {
	id  string
	bid *Bid
}

func (s *Market) Clear(id, actor string) string {
	r, err := s.round(id, "bidding")
	if err != "" {
		return err
	}
	if actor == r.Buyer {
		return "separation"
	}
	var offers []offer
	var available int64
	for key, b := range s.Bids {
		if b.Round != id || b.Status != "standing" {
			continue
		}
		if actor == b.Supplier {
			return "separation"
		}
		offers = append(offers, offer{key, b})
		available += b.Volume
	}
	if available < r.Volume {
		return "short"
	}
	sort.Slice(offers, func(i, j int) bool { return offers[i].bid.Price < offers[j].bid.Price })
	remaining := r.Volume
	for len(offers) > 0 {
		price := offers[0].bid.Price
		end := 0
		var volume int64
		for end < len(offers) && offers[end].bid.Price == price {
			volume += offers[end].bid.Volume
			end++
		}
		if remaining > 0 {
			r.Price = price
			fill := min(volume, remaining)
			apportion(offers[:end], fill, volume)
			remaining -= fill
		}
		for _, o := range offers[:end] {
			o.bid.Status = "rejected"
			if o.bid.Won > 0 {
				o.bid.Status = "awarded"
			}
		}
		offers = offers[end:]
	}
	r.Status, r.Auctioneer = "allocated", actor
	return ""
}

// All fractions at a price level have the same denominator. Only the
// remainders and bid IDs determine who receives the last whole units.
func apportion(level []offer, fill, volume int64) {
	left := fill
	for _, o := range level {
		o.bid.Won = o.bid.Volume * fill / volume
		left -= o.bid.Won
	}
	if left == 0 {
		return
	}
	sort.Slice(level, func(i, j int) bool {
		a, b := level[i], level[j]
		x, y := a.bid.Volume*fill%volume, b.bid.Volume*fill%volume
		if x == y {
			return a.id < b.id
		}
		return x > y
	})
	for _, o := range level[:left] {
		o.bid.Won++
	}
}

func (s *Market) Confirm(signer Mandates, id, actor, mandate string) string {
	r, err := s.round(id, "allocated")
	if err != "" {
		return err
	}
	if actor == r.Buyer || actor == r.Auctioneer {
		return "separation"
	}
	if err := signer.Authorize(id, actor, mandate, r.Unit, r.Volume); err != "" {
		return err
	}
	r.Status = "committed"
	return ""
}

func (s *Market) Book(id string) (map[string]*Bid, string) {
	if s.Rounds[id] == nil {
		return nil, "missing"
	}
	book := map[string]*Bid{}
	for key, b := range s.Bids {
		if b.Round == id && b.Status != "withdrawn" {
			book[key] = b
		}
	}
	return book, ""
}
