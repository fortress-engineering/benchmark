package grid

import (
	"fmt"
	"strconv"

	"network/wire"
)

func (m market) read(c wire.Command) wire.Result {
	rows := make(map[string]string)
	missing := wire.Result{Code: "missing"}
	switch c.Op {
	case "award":
		roundID, found := m.bids[c.ID]
		if !found {
			return missing
		}
		b := m.rounds[roundID].Bids[c.ID]
		rows[c.ID] = fmt.Sprintf("%s:%s:%d:%d:%s:%d", roundID, b.Supplier, b.Volume, b.Price, b.Status, b.Won)
	case "line":
		roundID, found := m.lines[c.ID]
		if !found {
			return missing
		}
		l := m.rounds[roundID].Lines[c.ID]
		u := l.Usage
		rows[c.ID] = fmt.Sprintf("%s:%s:%s:%d:%d:%d:%d:%s", roundID, l.Period, u.Facility, u.Last, u.Import, u.Export, u.Estimates, l.Status)
	case "payable", "evidence":
		roundID, found := m.invoices[c.ID]
		if !found {
			return missing
		}
		p := m.rounds[roundID].Invoices[c.ID]
		if c.Op == "payable" {
			rows[c.ID] = fmt.Sprintf("%s:%d:%s:%d", p.Bid, p.Amount, p.Status, p.Paid)
		} else {
			for id, amount := range p.Payments {
				rows[id] = strconv.Itoa(amount)
			}
		}
	default:
		r := m.rounds[c.ID]
		if r == nil {
			return missing
		}
		switch c.Op {
		case "round":
			auctioneer := r.Auctioneer
			if auctioneer == "" {
				auctioneer = "-"
			}
			rows[c.ID] = fmt.Sprintf("%s:%d:%s:%d:%d:%s:%s:%d", r.Unit, r.First, r.Buyer, r.Volume, r.Ceiling, r.Status, auctioneer, r.Price)
		case "book":
			for id, b := range r.Bids {
				if b.Status == "withdrawn" {
					continue
				}
				rows[id] = fmt.Sprintf("%s:%d:%d:%d", b.Supplier, b.Volume, b.Price, b.Won)
			}
		case "balance":
			if r.Status != "provisional" && r.Status != "balanced" && r.Status != "closed" {
				return wire.Result{Code: "conflict"}
			}
			b := r.Balance
			rows[c.ID] = fmt.Sprintf("%d:%d:%d:%d:%d:%d", b.Demand, r.Volume, b.Buy, b.Sell, b.Charge, b.EstimatedSlots)
		case "report":
			if r.Status != "closed" {
				return wire.Result{Code: "conflict"}
			}
			for _, p := range r.Invoices {
				if p.Status != "paid" {
					continue
				}
				b := r.Bids[p.Bid]
				rows[b.Supplier] = fmt.Sprintf("%d:%d", b.Won, p.Paid)
			}
		}
	}
	return wire.Result{Code: "ok", Rows: rows}
}
