// Package grid coordinates procurement with charter, metering and treasury.
package grid

import "network/group/energy/internal/market"

type Transfer struct {
	Principal int
	Status    string
}

type Charter interface {
	UnitStatus(id string) (string, string)
	Sign(round, actor, mandate, unit string, volume int) string
}
type Metering interface {
	Consumption(period string) (market.Consumption, string)
}
type Treasury interface {
	Wire(id string) (Transfer, string)
}

type Service struct {
	Store    market.Ledger
	Charter  Charter
	Metering Metering
	Treasury Treasury
}

func positive(n int) bool { return n > 0 && n <= 1000000 }

func (s Service) Invite(id, unit, buyer string, first, volume, maximum int) string {
	if s.Store.Rounds[id] != nil {
		return "duplicate"
	}
	if !positive(first) || !positive(volume) || !positive(maximum) {
		return "invalid"
	}
	status, code := s.Charter.UnitStatus(unit)
	if code != "" {
		return code
	}
	if status != "active" {
		return "conflict"
	}
	s.Store.Rounds[id] = &market.Round{Unit: unit, First: first, Buyer: buyer, Volume: volume, Ceiling: maximum, Status: "bidding"}
	return ""
}

func (s Service) round(id, state string) (*market.Round, string) {
	r := s.Store.Rounds[id]
	if r == nil {
		return nil, "missing"
	}
	if r.Status != state {
		return nil, "conflict"
	}
	return r, ""
}

func (s Service) Bid(id, round, supplier string, volume, price int) string {
	if s.Store.Bids[id] != nil {
		return "duplicate"
	}
	r, code := s.round(round, "bidding")
	if code != "" {
		return code
	}
	if supplier == r.Buyer {
		return "separation"
	}
	if s.Store.Bids.Standing(round).Includes(supplier) {
		return "duplicate"
	}
	if !positive(volume) || !positive(price) {
		return "invalid"
	}
	if price > r.Ceiling {
		return "ceiling"
	}
	s.Store.Bids[id] = &market.Bid{Round: round, Supplier: supplier, Volume: volume, Price: price, Status: "standing"}
	return ""
}

func (s Service) Withdraw(id, actor string) string {
	b := s.Store.Bids[id]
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

func (s Service) Void(id, actor string) string {
	r, code := s.round(id, "bidding")
	if code != "" {
		return code
	}
	if r.Buyer != actor {
		return "denied"
	}
	r.Status = "cancelled"
	for _, b := range s.Store.Bids.Standing(id) {
		b.Status = "rejected"
	}
	return ""
}

func (s Service) Clear(id, actor string) string {
	r, code := s.round(id, "bidding")
	if code != "" {
		return code
	}
	offers := s.Store.Bids.Standing(id)
	if r.Buyer == actor || offers.Includes(actor) {
		return "separation"
	}
	if offers.Volume() < r.Volume {
		return "short"
	}
	r.Clear(offers, actor)
	return ""
}

func (s Service) Confirm(id, actor, mandate string) string {
	r, code := s.round(id, "allocated")
	if code != "" {
		return code
	}
	if r.Buyer == actor || r.Auctioneer == actor {
		return "separation"
	}
	if code := s.Charter.Sign(id, actor, mandate, r.Unit, r.Volume); code != "" {
		return code
	}
	r.Status = "committed"
	return ""
}

func (s Service) Book(id string) (market.Bids, string) {
	if s.Store.Rounds[id] == nil {
		return nil, "missing"
	}
	bids := market.Bids{}
	for key, b := range s.Store.Bids {
		if b.Round == id && b.Status != "withdrawn" {
			bids[key] = b
		}
	}
	return bids, ""
}
