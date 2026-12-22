package main

import "network/wire"

type consignment struct {
	Purchase, Appointment, Status string
	Units, Gross, Tax             int
	Arrived, Late                 int
	Clerk, Checker, Invoice       string
}

func (s *supplyState) handleConsignment(c wire.Command, call wire.Call) wire.Result {
	d := s.Consignments[c.ID]
	if d == nil {
		return result("missing")
	}
	p := s.Purchases[d.Purchase]
	switch c.Op {
	case "inbound":
		return row(c.ID, d.Purchase, d.Appointment, d.Units, d.Gross, d.Tax,
			d.Status, d.Arrived, d.Late, d.Clerk, d.Checker)
	case "arrive":
		if d.Status != "scheduled" {
			return result("conflict")
		}
		if s.Today < s.Slots[d.Appointment].Day {
			return result("early")
		}
		if c.Actor == p.Awarder {
			return result("forbidden")
		}
		d.Status, d.Clerk = "received", c.Actor
		d.Arrived, d.Late = s.Today, max(0, s.Today-p.Arrival)
	case "accept":
		if d.Status != "received" {
			return result("conflict")
		}
		if c.Actor == d.Clerk {
			return result("forbidden")
		}
		d.Status, d.Checker = "cleared", c.Actor
	case "putaway":
		return d.putaway(c.ID, p, call)
	}
	return result("ok")
}

func (d *consignment) putaway(id string, p *purchase, call wire.Call) wire.Result {
	if d.Status == "stocked" {
		return result("ok")
	}
	if d.Status != "cleared" {
		return result("conflict")
	}
	reply := contact(call, "warehouse", wire.Command{
		Op: "receive", ID: "P:" + id, Site: p.Site, SKU: p.SKU, Units: d.Units,
	})
	// Only this committed consignment can issue this receipt key.
	if reply.Code != "ok" && reply.Code != "duplicate" {
		return reply
	}
	d.Status = "stocked"
	p.Received += d.Units
	if p.Received == p.Units {
		p.Status = "delivered"
	}
	return result("ok")
}

func (s *supplyState) quality(id string) wire.Result {
	var stocked, late, unitDays, outstanding int
	for _, p := range s.Purchases {
		if p.Vendor == id && p.Status != "terminated" {
			stocked += p.Received
			outstanding += p.Units - p.Received
		}
	}
	for _, d := range s.Consignments {
		if d.Status == "stocked" && d.Late > 0 && s.Purchases[d.Purchase].Vendor == id {
			late += d.Units
			unitDays += d.Late * d.Units
		}
	}
	return row(id, stocked, late, unitDays, outstanding)
}
