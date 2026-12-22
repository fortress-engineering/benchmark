package energy

import (
	"strconv"

	"network/group/energy/internal/procurement"
	"network/wire"
)

// Grid serves one auction, balancing or remittance operation.
func Grid(previous []byte, c wire.Command, call wire.Call) ([]byte, wire.Result) {
	s := restore("grid", previous, procurement.New)
	rows, err := gridCommand(s, c, peers{call})
	return reply("grid", previous, s, rows, err)
}

func gridCommand(s *procurement.Market, c wire.Command, p peers) (map[string]string, string) {
	id := c.ID
	amount := int64(c.Amount)
	switch c.Op {
	case "invite":
		return nil, s.Invite(p, id, c.Site, c.Actor, c.Day, int64(c.Units), amount)
	case "bid":
		return nil, s.Offer(id, c.Ref, c.Actor, int64(c.Units), amount)
	case "withdraw":
		return nil, s.Withdraw(id, c.Actor)
	case "void":
		return nil, s.Void(id, c.Actor)
	case "clear":
		return nil, s.Clear(id, c.Actor)
	case "confirm":
		return nil, s.Confirm(p, id, c.Actor, c.Ref)
	case "allocate":
		return nil, s.Allocate(p, id, c.Ref, c.Key)
	case "remove":
		return nil, s.Remove(id)
	case "reconcile":
		return nil, s.Reconcile(id, c.Actor, amount, int64(c.Tax))
	case "countersign":
		return nil, s.Countersign(id, c.Actor)
	case "invoice":
		return nil, s.Invoice(id, c.Ref, c.Actor, amount)
	case "reject":
		return nil, s.Reject(id, c.Actor)
	case "approve":
		return nil, s.Approve(id, c.Actor)
	case "settle":
		return nil, s.Settle(p, id, c.Ref)
	case "close":
		return nil, s.Close(id)
	case "award":
		b := s.Bids[id]
		if b == nil {
			return nil, "missing"
		}
		return one(id, b.Round, b.Supplier, b.Volume, b.Price, b.Status, b.Won), ""
	case "round":
		r := s.Rounds[id]
		if r == nil {
			return nil, "missing"
		}
		return one(id, r.Unit, r.First, r.Buyer, r.Volume, r.Ceiling, r.Status, r.Auctioneer, r.Price), ""
	case "book":
		book, err := s.Book(id)
		if err != "" {
			return nil, err
		}
		rows := map[string]string{}
		for key, b := range book {
			rows[key] = fields(b.Supplier, b.Volume, b.Price, b.Won)
		}
		return rows, ""
	case "line":
		l := s.Lines[id]
		if l == nil {
			return nil, "missing"
		}
		return one(id, l.Round, l.Period, l.Facility, l.Last, l.Import, l.Export, l.Estimates, l.Status), ""
	case "balance":
		b, err := s.Balance(id)
		if err != "" {
			return nil, err
		}
		return one(id, b.Demand, b.Contracted, b.Buy, b.Sell, b.Charge, b.EstimatedSlots), ""
	case "payable", "evidence":
		v := s.Invoices[id]
		if v == nil {
			return nil, "missing"
		}
		if c.Op == "payable" {
			return one(id, v.Bid, v.Amount, v.Status, v.Paid), ""
		}
		rows := map[string]string{}
		for key, principal := range v.Evidence {
			rows[key] = strconv.FormatInt(principal, 10)
		}
		return rows, ""
	case "report":
		report, err := s.Report(id)
		if err != "" {
			return nil, err
		}
		rows := map[string]string{}
		for supplier, v := range report {
			rows[supplier] = fields(v.Volume, v.Amount)
		}
		return rows, ""
	default:
		return nil, "unknown"
	}
}
