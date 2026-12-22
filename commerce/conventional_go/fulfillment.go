package main

import "network/wire"

// Only sales can issue S~ IDs. A persisted recall or pick decision rules
// out the opposite terminal operation, so a conflict on retry is decisive.
func (s *salesState) fulfill(c wire.Command, call wire.Call) wire.Result {
	v := s.Sales[c.ID]
	if v == nil {
		return result("missing")
	}
	o := s.Offers[v.Offer]
	id := "S~" + c.ID
	switch c.Op {
	case "progress":
		return row(c.ID, v.Offer, v.Actor, v.Status, v.Picker, v.ShippedDay, v.DeliveredDay, v.Invoice)
	case "allocate":
		if v.Status == "reserved" {
			return result("ok")
		}
		if v.Status != "committed" {
			return result("conflict")
		}
		r := contact(call, "warehouse", wire.Command{Op: "reserve", ID: id, Site: o.Site, SKU: o.SKU, Units: o.Units})
		if r.Code != "ok" && r.Code != "duplicate" {
			return r
		}
		v.Status = "reserved"
	case "recall", "pick":
		if v.Status != "reserved" {
			return result("conflict")
		}
		if c.Actor == v.Actor {
			return result("forbidden")
		}
		if c.Op == "recall" {
			v.Status = "recalling"
		} else {
			v.Status, v.Picker = "picking", c.Actor
		}
	case "cancel":
		if v.Status == "cancelled" {
			return result("ok")
		}
		if v.Status != "recalling" {
			return result("conflict")
		}
		r := contact(call, "warehouse", wire.Command{Op: "cancel", ID: id})
		if r.Code != "ok" && r.Code != "conflict" {
			return r
		}
		v.Status = "cancelled"
		s.releaseCommitment(o)
	case "ship":
		if v.Status == "shipped" {
			return result("ok")
		}
		if v.Status != "picking" {
			return result("conflict")
		}
		r := contact(call, "warehouse", wire.Command{Op: "dispatch", ID: id})
		if r.Code != "ok" && r.Code != "conflict" {
			return r
		}
		v.Status, v.ShippedDay = "shipped", s.Today
	case "route":
		if v.Status == "moving" {
			return result("ok")
		}
		if v.Status != "shipped" {
			return result("conflict")
		}
		r := contact(call, "carrier", wire.Command{Op: "book", ID: id, Ref: o.Buyer, Site: o.Site, Units: o.Units})
		if r.Code != "ok" {
			return r
		}
		v.Status = "moving"
	case "prove":
		if v.Status == "delivered" {
			return result("ok")
		}
		if v.Status != "moving" {
			return result("conflict")
		}
		r := contact(call, "carrier", wire.Command{Op: "track", ID: id})
		if r.Code != "ok" {
			return r
		}
		v.Status, v.DeliveredDay = "delivered", s.Today
	case "export":
		if v.Status == "exported" {
			return result("ok")
		}
		if v.Status != "delivered" {
			return result("conflict")
		}
		r := contact(call, "merchant", wire.Command{Op: "order", ID: id, SKU: o.SKU, Units: o.Units, Amount: o.Gross, Tax: o.Tax})
		if r.Code != "ok" && r.Code != "duplicate" {
			return r
		}
		v.Status = "exported"
	}
	return result("ok")
}
