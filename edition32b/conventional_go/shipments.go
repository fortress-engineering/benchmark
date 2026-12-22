package main

import "network/wire"

type shipment struct {
	Ref, Actor, Status string
}

func (m *merchantState) label(c wire.Command) wire.Result {
	if m.Shipments[c.ID] != nil {
		return result("duplicate")
	}
	r := m.Returns[c.Ref]
	if r == nil {
		return result("missing")
	}
	if r.Status != "authorized" {
		return result("conflict")
	}
	if r.LabelID != "" {
		return result("duplicate")
	}
	m.Shipments[c.ID] = &shipment{Ref: c.Ref, Actor: c.Actor, Status: "planned"}
	r.LabelID = c.ID
	return result("ok")
}

func (m *merchantState) handleShipment(c wire.Command, call wire.Call) wire.Result {
	s := m.Shipments[c.ID]
	if s == nil {
		return result("missing")
	}
	switch c.Op {
	case "shipment":
		return row(c.ID, s.Ref, s.Actor, s.Status)
	case "tender":
		if s.Status != "planned" {
			return result("ok")
		}
		r := m.Returns[s.Ref]
		reply := contact(call, "carrier", wire.Command{
			Op: "book", ID: c.ID, Ref: s.Ref, Site: r.Site, Units: r.Units,
		})
		if reply.Code != "ok" {
			return reply
		}
		s.Status = "moving"
	case "track":
		if s.Status == "planned" {
			return result("conflict")
		}
		if s.Status == "delivered" {
			return result("ok")
		}
		reply := contact(call, "carrier", wire.Command{Op: "track", ID: c.ID})
		if reply.Code != "ok" {
			return reply
		}
		s.Status = "delivered"
	}
	return result("ok")
}
