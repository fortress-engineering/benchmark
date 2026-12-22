package border

import "network/wire"

type delivery struct {
	Item, Status string
	Units        int
}

func (s *customsOffice) release(c wire.Command, call wire.Call) wire.Result {
	switch c.Op {
	case "permit":
		if s.Deliveries[c.ID] != nil {
			return result("duplicate")
		}
		i := s.Items[c.Ref]
		if i == nil {
			return result("missing")
		}
		if i.Status != "free" {
			return result("conflict")
		}
		if c.Units < 1 || c.Units > 1000000 {
			return result("invalid")
		}
		if c.Units > i.Units-i.Released-i.Reserved {
			return result("shortage")
		}
		i.Reserved += c.Units
		s.Deliveries[c.ID] = &delivery{Item: c.Ref, Units: c.Units, Status: "staged"}
		return result("ok")
	case "finish":
		d := s.Declarations[c.ID]
		if d == nil {
			return result("missing")
		}
		if d.Status != "cleared" {
			return result("conflict")
		}
		for _, id := range d.Items {
			if status := s.Items[id].Status; status != "stocked" && status != "removed" {
				return result("incomplete")
			}
		}
		d.Status = "closed"
		return result("ok")
	}
	v := s.Deliveries[c.ID]
	if v == nil {
		return result("missing")
	}
	i := s.Items[v.Item]
	switch c.Op {
	case "delivery":
		return row(c.ID, "%s:%d:%s", v.Item, v.Units, v.Status)
	case "retract":
		if v.Status != "staged" {
			return result("conflict")
		}
		i.Reserved -= v.Units
		v.Status = "cancelled"
	case "consign":
		if v.Status != "staged" {
			return result("conflict")
		}
		v.Status = "pending"
	case "unload":
		if v.Status != "pending" {
			return result("conflict")
		}
		r := peer(call, "warehouse", wire.Command{
			Op: "receive", ID: "B~" + c.ID, Site: s.Declarations[i.Declaration].Site, SKU: i.SKU, Units: v.Units,
		})
		// Only this immutable delivery can have created the receipt.
		if r.Code != "ok" && r.Code != "duplicate" {
			return r
		}
		i.Reserved -= v.Units
		i.Released += v.Units
		v.Status = "delivered"
		if i.Released == i.Units {
			i.Status = "stocked"
		}
	}
	return result("ok")
}
