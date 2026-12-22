package finance

import "network/wire"

type transfer struct {
	Facility                         string
	Principal, Toll, Expiry          int
	Maker, Mandate, Approver, Status string
}

func (t *treasury) draft(c wire.Command) wire.Result {
	if t.Wires[c.ID] != nil {
		return status("duplicate")
	}
	r := t.Corridors[c.Ref]
	if r == nil {
		return status("missing")
	}
	if r.Status != "active" {
		return status("conflict")
	}
	if !positive(c.Amount) || !date(c.Day) || c.Day < t.Today {
		return status("invalid")
	}
	t.Wires[c.ID] = &transfer{
		Facility: c.Ref, Principal: c.Amount, Toll: (c.Amount*r.Rate + 5000) / 10000,
		Expiry: c.Day, Maker: c.Actor, Status: "draft",
	}
	return status("ok")
}

// A booking connects a wire to the three records affected by a reservation.
// The route endpoints and pocket channel never change after creation.
type booking struct {
	*transfer
	route          *corridor
	source, target *pocket
}

func (b booking) reserve(c wire.Command, today int) wire.Result {
	if b.Status != "draft" {
		return status("conflict")
	}
	if b.Expiry < today {
		return status("expired")
	}
	if b.route.Status != "active" || b.source.Status != "open" || b.target.Status != "open" {
		return status("conflict")
	}
	if b.Maker == c.Actor {
		return status("separation")
	}
	if b.Principal+b.Toll > b.source.available() {
		return status("funds")
	}
	if b.Principal > b.route.Limit-b.route.Exposure {
		return status("limit")
	}
	b.source.Reserved += b.Principal + b.Toll
	b.target.Incoming += b.Principal
	b.route.Exposure += b.Principal
	b.Mandate, b.Approver, b.Status = c.Key, c.Actor, "held"
	return status("ok")
}

func (b booking) release() {
	b.source.Reserved -= b.Principal + b.Toll
	b.target.Incoming -= b.Principal
	b.route.Exposure -= b.Principal
}

func (t *treasury) process(c wire.Command, call wire.Call) wire.Result {
	w := t.Wires[c.ID]
	if w == nil {
		return status("missing")
	}
	r := t.Corridors[w.Facility]
	b := booking{transfer: w, route: r, source: t.Pockets[r.Source], target: t.Pockets[r.Target]}
	switch c.Op {
	case "wire":
		return row(c.ID, w.Facility, w.Principal, w.Toll, w.Expiry, w.Maker, w.Mandate, w.Approver, w.Status)
	case "reserve":
		return b.reserve(c, t.Today)
	case "approve":
		if w.Status != "held" {
			return status("conflict")
		}
		reply := contact(call, "charter", wire.Command{
			Op: "sign", ID: c.ID, Ref: w.Mandate, Site: b.source.Unit,
			Actor: w.Approver, Key: "treasury", Kind: "release", Amount: w.Principal,
		})
		if reply.Code != "ok" {
			return reply
		}
		w.Status = "ready"
	case "cancel":
		switch w.Status {
		case "draft":
		case "held", "ready":
			b.release()
		default:
			return status("conflict")
		}
		w.Status = "cancelled"
	case "submit":
		if w.Status != "ready" {
			return status("conflict")
		}
		w.Status = "pending"
	case "transmit", "locate":
		return b.clear(c, call)
	case "settle", "accept", "dispute", "recall", "uphold", "compensate":
		return b.settle(c, call)
	case "reconcile":
		return b.reconcile(c.ID, call)
	}
	return status("ok")
}

func (b booking) settle(c wire.Command, call wire.Call) wire.Result {
	switch c.Op {
	case "settle":
		if b.Status != "sent" {
			return status("conflict")
		}
		b.release()
		b.source.Cash -= b.Principal + b.Toll
		b.target.Cash += b.Principal
		b.target.Blocked += b.Principal
		b.route.Tolls += b.Toll
		b.Status = "posted"
	case "accept", "dispute":
		if b.Status != "posted" {
			return status("conflict")
		}
		if c.Actor == b.Maker || c.Actor == b.Approver {
			return status("separation")
		}
		if c.Op == "dispute" {
			b.Status = "contested"
			break
		}
		reply := contact(call, "charter", wire.Command{
			Op: "sign", ID: "a/" + c.ID, Ref: c.Key, Site: b.target.Unit,
			Actor: c.Actor, Key: "treasury", Kind: "receive", Amount: b.Principal,
		})
		if reply.Code != "ok" {
			return reply
		}
		b.target.Blocked -= b.Principal
		b.Status = "final"
	case "recall", "uphold":
		if b.Status != "contested" {
			return status("conflict")
		}
		if c.Op == "recall" {
			b.Status = "recalling"
		} else {
			b.Status = "posted"
		}
	case "compensate":
		if b.Status != "recalling" {
			return status("conflict")
		}
		reply := contact(call, "switchboard", b.payload("reverse", c.ID))
		if reply.Code != "ok" {
			return reply
		}
		b.target.Cash -= b.Principal
		b.target.Blocked -= b.Principal
		b.source.Cash += b.Principal
		b.Status = "reversed"
	}
	return status("ok")
}
