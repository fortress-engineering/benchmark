package border

import "network/wire"

type shipment struct {
	Batch, License, Sender, Carrier, Status string
	Units, Day                              int
	Receiver                                string
	Arrived, Received, Price, Settlement    int
}

func (s *transitOffice) book(c wire.Command) wire.Result {
	if s.Shipments[c.ID] != nil {
		return result("duplicate")
	}
	b := s.Batches[c.Ref]
	if b == nil {
		return result("missing")
	}
	if b.Status != "available" {
		return result("conflict")
	}
	r := s.Rights[c.Key]
	if r == nil {
		return result("missing")
	}
	if r.Status != "active" {
		return result("conflict")
	}
	if r.SKU != b.SKU {
		return result("mismatch")
	}
	if r.Destination == b.Origin {
		return result("domestic")
	}
	if r.Expiry < s.Today {
		return result("expired")
	}
	if c.Units < 1 || c.Units > 1000000 {
		return result("invalid")
	}
	if c.Units > b.Units-b.Held-b.Sent {
		return result("shortage")
	}
	if c.Units > r.Quota-r.Held-r.Sent {
		return result("quota")
	}
	b.Held += c.Units
	r.Held += c.Units
	s.Shipments[c.ID] = &shipment{Batch: c.Ref, License: c.Key, Units: c.Units, Sender: c.Actor, Status: "planned"}
	return result("ok")
}

func (s *transitOffice) assign(v *shipment, c wire.Command) wire.Result {
	if v.Status != "planned" {
		return result("conflict")
	}
	truck := s.Carriers[c.Ref]
	if truck == nil {
		return result("missing")
	}
	if truck.Status != "ready" {
		return result("conflict")
	}
	if truck.Dispatcher == v.Sender {
		return result("separation")
	}
	if truck.Capacity < v.Units {
		return result("capacity")
	}
	for _, other := range s.Shipments {
		if other.Carrier == c.Ref && other.Day == c.Day {
			switch other.Status {
			case "assigned", "securing", "loaded", "cancelling", "dispatching", "enroute":
				return result("busy")
			}
		}
	}
	if c.Day < s.Today || c.Day > s.Rights[v.License].Expiry {
		return result("invalid")
	}
	v.Carrier, v.Day, v.Status = c.Ref, c.Day, "assigned"
	return result("ok")
}

func (s *transitOffice) transport(c wire.Command, call wire.Call) wire.Result {
	v := s.Shipments[c.ID]
	if v == nil {
		return result("missing")
	}
	b, r := s.Batches[v.Batch], s.Rights[v.License]
	switch c.Op {
	case "shipment":
		if c.Version == 1 {
			return row(c.ID, "%s:%s:%d:%s:%s:%d:%s", v.Batch, v.License, v.Units, v.Sender, identifier(v.Carrier), v.Day, v.Status)
		}
		return row(c.ID, "%s:%s:%d:%s:%s:%d:%s:%d:%d", v.Batch, v.License, v.Units, v.Sender, identifier(v.Carrier), v.Day, v.Status, v.Arrived, v.Received)
	case "assign":
		return s.assign(v, c)
	case "unassign":
		if v.Status != "assigned" {
			return result("conflict")
		}
		v.Carrier, v.Day, v.Status = "", 0, "planned"
	case "approve":
		if v.Status != "assigned" {
			return result("conflict")
		}
		if s.Today != v.Day {
			return result("stale")
		}
		if r.Status != "active" {
			return result("conflict")
		}
		if c.Actor == v.Sender || c.Actor == s.Carriers[v.Carrier].Dispatcher {
			return result("separation")
		}
		reply := peer(call, "charter", wire.Command{
			Op: "sign", ID: c.ID, Ref: c.Ref, Site: c.Site, Actor: c.Actor, Key: "transit", Kind: "ship", Amount: v.Units,
		})
		if reply.Code != "ok" {
			return reply
		}
		v.Status = "securing"
	case "reserve":
		// The signature freezes permission, including across later revocation.
		if v.Status != "securing" {
			return result("conflict")
		}
		reply := peer(call, "warehouse", wire.Command{Op: "reserve", ID: "T~" + c.ID, Site: b.Site, SKU: b.SKU, Units: v.Units})
		if reply.Code != "ok" && reply.Code != "duplicate" {
			return reply
		}
		v.Status = "loaded"
	case "cancel":
		if v.Status != "planned" && v.Status != "assigned" {
			return result("conflict")
		}
		b.Held -= v.Units
		r.Held -= v.Units
		v.Status = "cancelled"
	case "recall":
		if v.Status != "loaded" {
			return result("conflict")
		}
		v.Status = "cancelling"
	case "depart":
		if v.Status != "loaded" {
			return result("conflict")
		}
		v.Status = "dispatching"
	case "release", "dispatch":
		// Once intent is committed, only one terminal warehouse operation is
		// possible for this reservation. A conflict confirms an earlier try.
		op := "dispatch"
		if c.Op == "release" {
			if v.Status != "cancelling" {
				return result("conflict")
			}
			op = "cancel"
		} else if v.Status != "dispatching" {
			return result("conflict")
		}
		reply := peer(call, "warehouse", wire.Command{Op: op, ID: "T~" + c.ID})
		if reply.Code != "ok" && reply.Code != "conflict" {
			return reply
		}
		b.Held -= v.Units
		r.Held -= v.Units
		if op == "dispatch" {
			b.Sent += v.Units
			r.Sent += v.Units
			v.Status = "enroute"
		} else {
			v.Status = "cancelled"
		}
	}
	return result("ok")
}
