// Package grid owns procurement, energy balancing and supplier settlement.
package grid

import (
	"network/group/energy/internal/archive"
	"network/wire"
)

func Handle(previous []byte, c wire.Command, call wire.Call) ([]byte, wire.Result) {
	rounds := make(map[string]*round)
	archive.Load("grid", previous, &rounds)
	m := index(rounds)
	switch c.Op {
	case "round", "award", "book", "line", "balance", "payable", "evidence", "report":
		return previous, m.read(c)
	}
	reply := wire.Result{Code: m.change(c, peers{call})}
	if reply.Code != "ok" {
		return previous, reply
	}
	return archive.Save("grid", rounds), reply
}

func (m market) change(c wire.Command, p peers) string {
	switch c.Op {
	case "invite":
		return m.invite(c.ID, c.Site, c.Actor, c.Day, c.Units, c.Amount, p)
	case "bid":
		if _, used := m.bids[c.ID]; used {
			return "duplicate"
		}
		r := m.rounds[c.Ref]
		if r == nil {
			return "missing"
		}
		return r.offer(c.ID, c.Actor, c.Units, c.Amount)
	case "withdraw":
		roundID, found := m.bids[c.ID]
		if !found {
			return "missing"
		}
		return m.rounds[roundID].Bids[c.ID].withdraw(c.Actor)
	case "allocate":
		return m.allocate(c.ID, c.Ref, c.Key, p.usage)
	case "remove":
		roundID, found := m.lines[c.ID]
		if !found {
			return "missing"
		}
		return m.rounds[roundID].remove(c.ID)
	case "invoice":
		if _, used := m.invoices[c.ID]; used {
			return "duplicate"
		}
		roundID, found := m.bids[c.Ref]
		if !found {
			return "missing"
		}
		return m.rounds[roundID].invoice(c.ID, c.Ref, c.Actor, c.Amount)
	case "reject", "approve":
		roundID, found := m.invoices[c.ID]
		if !found {
			return "missing"
		}
		r := m.rounds[roundID]
		if c.Op == "reject" {
			return r.reject(c.ID, c.Actor)
		}
		return r.approve(c.ID, c.Actor)
	case "settle":
		return m.settle(c.ID, c.Ref, p.principal)
	case "void", "clear", "confirm", "reconcile", "countersign", "close":
		r := m.rounds[c.ID]
		if r == nil {
			return "missing"
		}
		switch c.Op {
		case "void":
			return r.void(c.Actor)
		case "clear":
			return r.clear(c.Actor)
		case "confirm":
			return r.confirm(c.ID, c.Actor, c.Ref, p)
		case "reconcile":
			return r.reconcile(c.Actor, c.Amount, c.Tax)
		case "countersign":
			return r.countersign(c.Actor)
		default:
			return r.close()
		}
	default:
		return "unknown"
	}
}
