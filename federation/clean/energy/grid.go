package energy

import (
	"fmt"
	"network/group/energy/internal/grid"
	"network/group/energy/internal/market"
	"network/wire"
	"strconv"
)

var _ wire.Handler = Grid

func Grid(previous []byte, c wire.Command, call wire.Call) ([]byte, wire.Result) {
	store := market.NewLedger()
	restore("grid", previous, &store)
	p := peers{call}
	s := grid.Service{Store: store, Charter: p, Metering: p, Treasury: p}
	return commit("grid", previous, store, gridCommand(s, c))
}

func gridCommand(s grid.Service, c wire.Command) wire.Result {
	switch c.Op {
	case "invite":
		return mutation(s.Invite(c.ID, c.Site, c.Actor, c.Day, c.Units, c.Amount))
	case "bid":
		return mutation(s.Bid(c.ID, c.Ref, c.Actor, c.Units, c.Amount))
	case "withdraw":
		return mutation(s.Withdraw(c.ID, c.Actor))
	case "void":
		return mutation(s.Void(c.ID, c.Actor))
	case "clear":
		return mutation(s.Clear(c.ID, c.Actor))
	case "confirm":
		return mutation(s.Confirm(c.ID, c.Actor, c.Ref))
	case "allocate":
		return mutation(s.Allocate(c.ID, c.Ref, c.Key))
	case "remove":
		return mutation(s.Remove(c.ID))
	case "reconcile":
		return mutation(s.Reconcile(c.ID, c.Actor, c.Amount, c.Tax))
	case "countersign":
		return mutation(s.Countersign(c.ID, c.Actor))
	case "invoice":
		return mutation(s.Invoice(c.ID, c.Ref, c.Actor, c.Amount))
	case "reject":
		return mutation(s.Reject(c.ID, c.Actor))
	case "approve":
		return mutation(s.Approve(c.ID, c.Actor))
	case "settle":
		return mutation(s.Settle(c.ID, c.Ref))
	case "close":
		return mutation(s.Close(c.ID))
	default:
		return gridRead(s, c)
	}
}

func gridRead(s grid.Service, c wire.Command) wire.Result {
	rows := map[string]string{}
	switch c.Op {
	case "award":
		b := s.Store.Bids[c.ID]
		if b == nil {
			return reply("missing", nil)
		}
		return row(c.ID, "%s:%s:%d:%d:%s:%d", b.Round, b.Supplier, b.Volume, b.Price, b.Status, b.Won)
	case "round":
		r := s.Store.Rounds[c.ID]
		if r == nil {
			return reply("missing", nil)
		}
		return row(c.ID, "%s:%d:%s:%d:%d:%s:%s:%d", r.Unit, r.First, r.Buyer, r.Volume, r.Ceiling, r.Status, identifier(r.Auctioneer), r.Price)
	case "book":
		book, code := s.Book(c.ID)
		for id, b := range book {
			rows[id] = fmt.Sprintf("%s:%d:%d:%d", b.Supplier, b.Volume, b.Price, b.Won)
		}
		return reply(code, rows)
	case "line":
		l := s.Store.Lines[c.ID]
		if l == nil {
			return reply("missing", nil)
		}
		return row(c.ID, "%s:%s:%s:%d:%d:%d:%d:%s", l.Round, l.Period, l.Facility, l.Last, l.Import, l.Export, l.Estimates, l.Status)
	case "balance":
		b, code := s.Balance(c.ID)
		if code != "" {
			return reply(code, nil)
		}
		return row(c.ID, "%d:%d:%d:%d:%d:%d", b.Demand, b.Contracted, b.Buy, b.Sell, b.Charge, b.EstimatedSlots)
	case "payable", "evidence":
		i := s.Store.Invoices[c.ID]
		if i == nil {
			return reply("missing", nil)
		}
		if c.Op == "payable" {
			return row(c.ID, "%s:%d:%s:%d", i.Bid, i.Amount, i.Status, i.Paid)
		}
		for id, principal := range i.Evidence {
			rows[id] = strconv.Itoa(principal)
		}
		return reply("", rows)
	case "report":
		payments, code := s.Report(c.ID)
		for id, p := range payments {
			rows[id] = fmt.Sprintf("%d:%d", p.Volume, p.Amount)
		}
		return reply(code, rows)
	default:
		return reply("unknown", nil)
	}
}
