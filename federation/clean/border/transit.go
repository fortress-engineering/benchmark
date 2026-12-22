package border

import (
	"network/group/border/internal/transit"
	"network/wire"
)

func transitRequest(t transit.Control, c wire.Command) wire.Result {
	id := c.ID
	switch c.Op {
	case "advance":
		return status(t.Advance(c.Day))
	case "register":
		return status(t.Register(id, c.Ref, c.SKU, c.Site, c.Units))
	case "validate":
		return status(t.Validate(id))
	case "admit":
		return status(t.Admit(id))
	case "void":
		return status(t.Void(id))
	case "license":
		return status(t.License(id, c.Kind, c.SKU, c.Day, c.Units))
	case "revoke":
		return status(t.Revoke(id))
	case "carrier":
		return status(t.Carrier(id, c.Actor, c.Amount))
	case "ground":
		return status(t.Ground(id))
	case "restore":
		return status(t.Restore(id))
	case "book":
		return status(t.Book(id, c.Ref, c.Key, c.Units, c.Actor))
	case "assign":
		return status(t.Assign(id, c.Ref, c.Day))
	case "unassign":
		return status(t.Unassign(id))
	case "approve":
		return status(t.Approve(id, c.Ref, c.Site, c.Actor))
	case "reserve":
		return status(t.Reserve(id))
	case "cancel":
		return status(t.Cancel(id))
	case "recall":
		return status(t.Recall(id))
	case "release":
		return status(t.Release(id))
	case "depart":
		return status(t.Depart(id))
	case "dispatch":
		return status(t.Dispatch(id))
	case "receive":
		return status(t.Receive(id, c.Actor, c.Units))
	case "survey":
		return status(t.Survey(id, c.Actor, c.Amount))
	case "recover":
		return status(t.Recover(id, c.Units))
	case "settle":
		return status(t.Settle(id, c.Amount))
	default:
		return transitProjection(t, c)
	}
}

func transitProjection(t transit.Control, c wire.Command) wire.Result {
	id := c.ID
	switch c.Op {
	case "batch":
		if b := t.Batches[id]; b != nil {
			return one(id, b.Delivery, b.Item, b.SKU, b.Site, b.Units, b.Status, b.Declaration, b.Importer, b.Origin, b.Held, b.Sent)
		}
	case "authority":
		if r := t.Rights[id]; r != nil {
			return one(id, r.Destination, r.SKU, r.Expiry, r.Quota, r.Status, r.Held, r.Sent)
		}
	case "shipment":
		if s := t.Shipments[id]; s != nil {
			fields := []any{s.Batch, s.License, s.Units, s.Sender, s.Carrier, s.Day, s.Status}
			if c.Version != 1 {
				fields = append(fields, s.Arrived, s.Received)
			}
			return one(id, fields...)
		}
	case "loss":
		if s := t.Shipments[id]; s != nil {
			return one(id, s.Receiver, s.Missing(), s.Price, s.Exposure(), s.Settlement)
		}
	case "arrivals":
		arrivals, err := t.Arrivals(id)
		if err != "" {
			return status(err)
		}
		rows := make(map[string]string, len(arrivals))
		for shipment, a := range arrivals {
			rows[shipment] = row(a.Day, a.Delay, a.Received, a.Missing)
		}
		return wire.Result{Code: "ok", Rows: rows}
	default:
		return status("unknown")
	}
	return status("missing")
}
