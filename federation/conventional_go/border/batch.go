package border

import "network/wire"

type batch struct {
	Delivery, Item, SKU, Site, Status string
	Declaration, Importer, Origin     string
	Units, Held, Sent                 int
}

// Intake traverses the three customs projections one committed step at a
// time. Only admission makes the batch available for booking.
func (s *transitOffice) intake(c wire.Command, call wire.Call) wire.Result {
	b := s.Batches[c.ID]
	if c.Op == "register" {
		if b != nil {
			return result("duplicate")
		}
		for _, other := range s.Batches {
			if other.Status != "void" && other.Delivery == c.Ref {
				return result("duplicate")
			}
		}
		if c.Units < 1 || c.Units > 1000000 {
			return result("invalid")
		}
		delivery, r := projection(call, "customs", "delivery", c.Ref, 3)
		if r.Code != "ok" {
			return r
		}
		if delivery[2] != "delivered" {
			return result("waiting")
		}
		if number(delivery[1]) != c.Units {
			return result("mismatch")
		}
		s.Batches[c.ID] = &batch{
			Delivery: c.Ref, Item: delivery[0], SKU: c.SKU, Site: c.Site, Units: c.Units, Status: "provisional",
		}
		return result("ok")
	}

	if b == nil {
		return result("missing")
	}
	switch c.Op {
	case "validate":
		if b.Status != "provisional" {
			return result("conflict")
		}
		goods, r := projection(call, "customs", "item", b.Item, 10)
		if r.Code != "ok" {
			return r
		}
		if goods[1] != b.SKU || number(goods[8]) < b.Units {
			return result("mismatch")
		}
		b.Declaration, b.Status = goods[0], "checked"
	case "admit":
		if b.Status != "checked" {
			return result("conflict")
		}
		entry, r := projection(call, "customs", "declaration", b.Declaration, 9)
		if r.Code != "ok" {
			return r
		}
		if entry[1] != b.Site {
			return result("mismatch")
		}
		b.Importer, b.Origin, b.Status = entry[0], entry[2], "available"
	case "void":
		if b.Status != "provisional" && b.Status != "checked" {
			return result("conflict")
		}
		b.Status = "void"
	case "batch":
		return row(c.ID, "%s:%s:%s:%s:%d:%s:%s:%s:%s:%d:%d", b.Delivery, b.Item, b.SKU, b.Site, b.Units, b.Status, identifier(b.Declaration), identifier(b.Importer), identifier(b.Origin), b.Held, b.Sent)
	}
	return result("ok")
}
