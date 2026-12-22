package finance

import (
	"fmt"
	"network/group/finance/treasury"
	"network/wire"
)

func Treasury(previous []byte, c wire.Command, call wire.Call) ([]byte, wire.Result) {
	b := loadBook(previous)
	if b == nil {
		return previous, reply("corrupt")
	}
	result := paymentRequest(b, c, bridge{call})
	if result.Code != "ok" || result.Rows != nil {
		return previous, result
	}
	return seal("treasury", b), result
}

func paymentRequest(b *treasury.Book, c wire.Command, peers bridge) wire.Result {
	id := c.ID
	switch c.Op {
	case "pocket":
		return reply(b.Open(id, c.Ref, c.Kind, peers))
	case "deposit":
		return reply(b.Deposit(id, c.Ref, c.Amount))
	case "suspend", "reopen":
		return reply(b.Suspend(id, c.Op == "suspend"))
	case "corridor":
		return reply(b.Corridor(id, c.Ref, c.Key, c.Amount, c.Tax))
	case "amend":
		return reply(b.Amend(id, c.Amount, c.Tax))
	case "stop", "start":
		return reply(b.Stop(id, c.Op == "stop"))
	case "advance":
		return reply(b.Advance(c.Day))
	case "draft":
		return reply(b.Draft(id, c.Ref, c.Amount, c.Day, c.Actor))
	case "position":
		p := b.Pockets[id]
		if p == nil {
			return reply("missing")
		}
		return row(id, "%s:%s:%s:%s:%d:%d:%d:%d:%d", p.Unit, p.Company, p.Channel, p.Status, p.Cash, p.Reserved, p.Incoming, p.Blocked, p.Available())
	case "route":
		f := b.Facilities[id]
		if f == nil {
			return reply("missing")
		}
		return row(id, "%s:%s:%d:%d:%s:%d:%d", f.Source, f.Target, f.Limit, f.Rate, f.Status, f.Exposure, f.Tolls)
	case "balance":
		rows := make(map[string]string)
		for company, p := range b.Balance() {
			rows[company] = fmt.Sprintf("%d:%d:%d:%d", p.Cash, p.Reserved, p.Incoming, p.Blocked)
		}
		return wire.Result{Code: "ok", Rows: rows}
	case "reserve", "approve", "cancel", "submit", "transmit", "locate", "settle", "accept", "dispute", "uphold", "recall", "compensate", "wire", "reconcile":
		t, code := b.Transfer(id)
		if code != "ok" {
			return reply(code)
		}
		return transferRequest(t, c, peers)
	default:
		return reply("unknown")
	}
}

func transferRequest(t *treasury.Transfer, c wire.Command, peers bridge) wire.Result {
	switch c.Op {
	case "reserve":
		return reply(t.Reserve(c.Key, c.Actor))
	case "approve":
		return reply(t.Approve(peers))
	case "cancel":
		return reply(t.Cancel())
	case "submit":
		return reply(t.Submit())
	case "transmit":
		return reply(t.Transmit(peers))
	case "locate":
		return reply(t.Locate(peers))
	case "settle":
		return reply(t.Settle())
	case "accept":
		return reply(t.Accept(c.Key, c.Actor, peers))
	case "dispute":
		return reply(t.Dispute(c.Actor))
	case "uphold", "recall":
		return reply(t.Resolve(c.Op == "recall"))
	case "compensate":
		return reply(t.Compensate(peers))
	case "wire":
		return row(c.ID, "%s:%d:%d:%d:%s:%s:%s:%s", t.Facility, t.Principal, t.Toll, t.Expiry, t.Maker, optional(t.Mandate), optional(t.Approver), t.Status)
	case "reconcile":
		status, code := t.Reconcile(peers)
		if code != "ok" {
			return reply(code)
		}
		return row(c.ID, "%s", status)
	default:
		return reply("unknown")
	}
}
