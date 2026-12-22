package energy

import (
	"fmt"
	"strconv"

	"network/wire"
)

type invoice struct {
	Bid, Status  string
	Amount, Paid int64
	Wires        map[string]int64
}

func (s *market) issue(c wire.Command) wire.Result {
	if s.Invoices[c.ID] != nil {
		return result("duplicate")
	}
	b := s.Bids[c.Ref]
	if b == nil {
		return result("missing")
	}
	r := s.Rounds[b.Round]
	if b.Status != "awarded" || r.Status != "balanced" {
		return result("conflict")
	}
	if c.Actor != b.Supplier {
		return result("denied")
	}
	if int64(c.Amount) != b.Won*r.Price {
		return result("mismatch")
	}
	for _, v := range s.Invoices {
		if v.Bid == c.Ref && v.Status != "void" {
			return result("duplicate")
		}
	}
	s.Invoices[c.ID] = &invoice{Bid: c.Ref, Amount: int64(c.Amount), Status: "pending", Wires: map[string]int64{}}
	return result("ok")
}

func (s *market) remit(c wire.Command, call wire.Call) wire.Result {
	v := s.Invoices[c.ID]
	if v == nil {
		return result("missing")
	}
	b := s.Bids[v.Bid]
	r := s.Rounds[b.Round]
	switch c.Op {
	case "reject":
		if v.Status != "pending" {
			return result("conflict")
		}
		if c.Actor != r.Buyer {
			return result("denied")
		}
		v.Status = "void"
	case "approve":
		if v.Status != "pending" {
			return result("conflict")
		}
		if c.Actor == b.Supplier || c.Actor == r.Buyer || c.Actor == r.Auctioneer {
			return result("separation")
		}
		v.Status = "approved"
	case "settle":
		if v.Status != "approved" && v.Status != "partial" {
			return result("conflict")
		}
		return s.settle(v, c.Ref, call)
	case "payable":
		return row(c.ID, "%s:%d:%s:%d", v.Bid, v.Amount, v.Status, v.Paid)
	case "evidence":
		out := map[string]string{}
		for id, amount := range v.Wires {
			out[id] = strconv.FormatInt(amount, 10)
		}
		return rows(out)
	}
	return result("ok")
}

func (s *market) settle(v *invoice, id string, call wire.Call) wire.Result {
	for _, other := range s.Invoices {
		if _, used := other.Wires[id]; used {
			return result("duplicate")
		}
	}
	transfer, reply := projection(call, "treasury", "wire", id, 8)
	if reply.Code != "ok" {
		return reply
	}
	if transfer[7] != "final" {
		return result("waiting")
	}
	principal := number(transfer[1])
	if principal > v.Amount-v.Paid {
		return result("excess")
	}
	v.Wires[id] = principal
	v.Paid += principal
	v.Status = "partial"
	if v.Paid == v.Amount {
		v.Status = "paid"
	}
	return result("ok")
}

func (s *market) finalize(c wire.Command) wire.Result {
	r := s.Rounds[c.ID]
	if r == nil {
		return result("missing")
	}
	if c.Op == "close" {
		if r.Status != "balanced" {
			return result("conflict")
		}
		paid := map[string]bool{}
		for _, v := range s.Invoices {
			if v.Status == "paid" {
				paid[v.Bid] = true
			}
		}
		for id, b := range s.Bids {
			if b.Round == c.ID && b.Status == "awarded" && !paid[id] {
				return result("incomplete")
			}
		}
		r.Status = "closed"
		return result("ok")
	}
	if r.Status != "closed" {
		return result("conflict")
	}
	out := map[string]string{}
	for _, b := range s.Bids {
		if b.Round == c.ID && b.Status == "awarded" {
			out[b.Supplier] = fmt.Sprintf("%d:%d", b.Won, b.Won*r.Price)
		}
	}
	return rows(out)
}
