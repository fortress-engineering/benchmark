package border

import (
	"network/group/border/internal/transit"
	"network/wire"
)

func transitWrite(l *transit.Ledger, c wire.Command, p peers) string {
	switch c.Op {
	case "advance":
		return l.Advance(c.Day)
	case "register":
		return l.Register(c.ID, c.Ref, c.SKU, c.Site, c.Units, p)
	case "validate":
		return l.Validate(c.ID, p)
	case "admit":
		return l.Admit(c.ID, p)
	case "void":
		return l.Void(c.ID)
	case "license":
		return l.License(c.ID, c.Kind, c.SKU, c.Day, c.Units)
	case "revoke":
		return l.Revoke(c.ID)
	case "carrier":
		return l.Carrier(c.ID, c.Actor, c.Amount)
	case "ground":
		return l.Ground(c.ID)
	case "restore":
		return l.Restore(c.ID)
	case "book":
		return l.Book(c.ID, c.Ref, c.Key, c.Units, c.Actor)
	case "assign":
		return l.Assign(c.ID, c.Ref, c.Day)
	case "unassign":
		return l.Unassign(c.ID)
	case "approve":
		return l.Approve(c.ID, c.Ref, c.Site, c.Actor, p)
	case "reserve":
		return l.Reserve(c.ID, p)
	case "cancel":
		return l.Cancel(c.ID)
	case "recall":
		return l.Recall(c.ID)
	case "release":
		return l.Release(c.ID, p)
	case "depart":
		return l.Depart(c.ID)
	case "dispatch":
		return l.Dispatch(c.ID, p)
	case "receive":
		return l.Receive(c.ID, c.Actor, c.Units)
	case "survey":
		return l.Survey(c.ID, c.Actor, c.Amount)
	case "recover":
		return l.Recover(c.ID, c.Units)
	case "settle":
		return l.Settle(c.ID, c.Amount)
	default:
		return "unknown"
	}
}

func transitRead(l *transit.Ledger, c wire.Command) (wire.Result, bool) {
	id := c.ID
	switch c.Op {
	case "batch":
		if b := l.Batches[id]; b != nil {
			return row(id, b.Delivery, b.Item, b.SKU, b.Site, b.Units, b.Status, b.Declaration, b.Importer, b.Origin, b.Held, b.Sent), true
		}
	case "authority":
		if r := l.Rights[id]; r != nil {
			return row(id, r.Destination, r.SKU, r.Expiry, r.Quota, r.Status, r.Held, r.Sent), true
		}
	case "shipment":
		if s := l.Shipments[id]; s != nil {
			values := []any{s.Batch, s.License, s.Units, s.Sender, s.Carrier, s.Day, s.Status}
			if c.Version != 1 {
				values = append(values, s.Arrived, s.Received)
			}
			return row(id, values...), true
		}
	case "loss":
		if s := l.Shipments[id]; s != nil {
			return row(id, s.Receiver, s.Missing(), s.Price, s.Exposure(), s.Settlement), true
		}
	case "arrivals":
		arrivals, failure := l.Arrivals(id)
		if failure != "" {
			return wire.Result{Code: failure}, true
		}
		rows := make(map[string]string, len(arrivals))
		for shipment, a := range arrivals {
			rows[shipment] = fields(a.Day, a.Delay, a.Received, a.Missing)
		}
		return wire.Result{Code: "ok", Rows: rows}, true
	default:
		return wire.Result{}, false
	}
	return wire.Result{Code: "missing"}, true
}
