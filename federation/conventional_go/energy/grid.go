package energy

import (
	"fmt"

	"network/wire"
)

type market struct {
	Rounds   map[string]*round
	Bids     map[string]*bid
	Lines    map[string]*line
	Invoices map[string]*invoice
}

type round struct {
	Unit, Buyer, Auctioneer, Status string
	First                           int
	Volume, Ceiling, Price          int64
	Balance                         settlement
}

type bid struct {
	Round, Supplier, Status string
	Volume, Price, Won      int64
}

// Grid operates uniform-price auctions and accounts for energy and payments.
func Grid(previous []byte, c wire.Command, call wire.Call) ([]byte, wire.Result) {
	var s market
	if previous == nil {
		s.Rounds = make(map[string]*round)
		s.Bids = make(map[string]*bid)
		s.Lines = make(map[string]*line)
		s.Invoices = make(map[string]*invoice)
	} else {
		decode(previous, &s)
		if s.Rounds == nil || s.Bids == nil || s.Lines == nil || s.Invoices == nil {
			panic("invalid grid snapshot")
		}
	}
	return finish(previous, &s, s.apply(c, call))
}

func (s *market) apply(c wire.Command, call wire.Call) wire.Result {
	switch c.Op {
	case "invite":
		return s.invite(c, call)
	case "bid":
		return s.offer(c)
	case "withdraw", "award":
		b := s.Bids[c.ID]
		if b == nil {
			return result("missing")
		}
		if c.Op == "award" {
			return row(c.ID, "%s:%s:%d:%d:%s:%d", b.Round, b.Supplier, b.Volume, b.Price, b.Status, b.Won)
		}
		if b.Status != "standing" {
			return result("conflict")
		}
		if c.Actor != b.Supplier {
			return result("denied")
		}
		b.Status = "withdrawn"
		return result("ok")
	case "void", "clear", "confirm", "round", "book":
		return s.auction(c, call)
	case "allocate":
		return s.allocate(c, call)
	case "line", "remove":
		return s.consumption(c)
	case "reconcile", "countersign", "balance":
		return s.balancing(c)
	case "invoice":
		return s.issue(c)
	case "approve", "reject", "settle", "payable", "evidence":
		return s.remit(c, call)
	case "close", "report":
		return s.finalize(c)
	default:
		return result("unknown")
	}
}

func positive(v int) bool { return v >= 1 && v <= 1_000_000 }

func (s *market) invite(c wire.Command, call wire.Call) wire.Result {
	if s.Rounds[c.ID] != nil {
		return result("duplicate")
	}
	if !positive(c.Day) || !positive(c.Units) || !positive(c.Amount) {
		return result("invalid")
	}
	unit, reply := projection(call, "charter", "unit", c.Site, 4)
	if reply.Code != "ok" {
		return reply
	}
	if unit[3] != "active" {
		return result("conflict")
	}
	s.Rounds[c.ID] = &round{
		Unit: c.Site, Buyer: c.Actor, First: c.Day,
		Volume: int64(c.Units), Ceiling: int64(c.Amount), Status: "bidding",
	}
	return result("ok")
}

func (s *market) offer(c wire.Command) wire.Result {
	if s.Bids[c.ID] != nil {
		return result("duplicate")
	}
	r := s.Rounds[c.Ref]
	if r == nil {
		return result("missing")
	}
	if r.Status != "bidding" {
		return result("conflict")
	}
	if r.Buyer == c.Actor {
		return result("separation")
	}
	for _, b := range s.Bids {
		if b.Round == c.Ref && b.Supplier == c.Actor && b.Status == "standing" {
			return result("duplicate")
		}
	}
	if !positive(c.Units) || !positive(c.Amount) {
		return result("invalid")
	}
	if int64(c.Amount) > r.Ceiling {
		return result("ceiling")
	}
	s.Bids[c.ID] = &bid{Round: c.Ref, Supplier: c.Actor, Status: "standing", Volume: int64(c.Units), Price: int64(c.Amount)}
	return result("ok")
}

func (s *market) auction(c wire.Command, call wire.Call) wire.Result {
	r := s.Rounds[c.ID]
	if r == nil {
		return result("missing")
	}
	switch c.Op {
	case "void":
		if r.Status != "bidding" {
			return result("conflict")
		}
		if c.Actor != r.Buyer {
			return result("denied")
		}
		r.Status = "cancelled"
		for _, b := range s.Bids {
			if b.Round == c.ID && b.Status == "standing" {
				b.Status = "rejected"
			}
		}
	case "clear":
		if r.Status != "bidding" {
			return result("conflict")
		}
		return s.clear(c.ID, c.Actor, r)
	case "confirm":
		if r.Status != "allocated" {
			return result("conflict")
		}
		if c.Actor == r.Buyer || c.Actor == r.Auctioneer {
			return result("separation")
		}
		reply := request(call, "charter", wire.Command{
			Op: "sign", ID: c.ID, Actor: c.Actor, Ref: c.Ref, Site: r.Unit,
			Key: "grid", Kind: "procure", Amount: int(r.Volume),
		})
		if reply.Code != "ok" {
			return reply
		}
		r.Status = "committed"
	case "round":
		return row(c.ID, "%s:%d:%s:%d:%d:%s:%s:%d", r.Unit, r.First, r.Buyer, r.Volume, r.Ceiling, r.Status, identifier(r.Auctioneer), r.Price)
	case "book":
		out := map[string]string{}
		for id, b := range s.Bids {
			if b.Round == c.ID && b.Status != "withdrawn" {
				out[id] = fmt.Sprintf("%s:%d:%d:%d", b.Supplier, b.Volume, b.Price, b.Won)
			}
		}
		return rows(out)
	}
	return result("ok")
}
