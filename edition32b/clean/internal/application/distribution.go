package application

import "network/internal/domain"

type Distribution interface {
	Shipping
	Reserve(id, site, sku string, units int) domain.Fault
	Cancel(id string) domain.Fault
	Dispatch(id string) domain.Fault
	ImportOrder(id, sku string, units, gross, tax int) domain.Fault
}

// Each command crosses at most one boundary. Only this office can
// issue these IDs, and pick and recall are mutually exclusive durable
// decisions. Thus the terminal reservation conflict identifies the
// outcome of a previous attempt even if its reply was lost.
func (s *Sales) fulfill(c Command, peers Distribution) domain.Fault {
	sale := s.Sales[c.ID]
	if sale == nil {
		return missing
	}
	o := s.Offers[sale.Offer]
	switch c.Op {
	case "recall", "pick":
		return sale.Decide(c.Actor, c.Op == "recall")
	case "allocate":
		if sale.Status == "reserved" {
			return ""
		}
		if sale.Status != "committed" {
			return domain.Conflict
		}
		if f := peers.Reserve(c.ID, o.Site, o.SKU, o.Units); f != "" && f != duplicate {
			return f
		}
		sale.Status = "reserved"
	case "cancel":
		if sale.Status == "cancelled" {
			return ""
		}
		if sale.Status != "recalling" {
			return domain.Conflict
		}
		if f := peers.Cancel(c.ID); f != "" && f != domain.Conflict {
			return f
		}
		sale.Cancel(s.resources(o))
	case "ship":
		if sale.Status == "shipped" {
			return ""
		}
		if sale.Status != "picking" {
			return domain.Conflict
		}
		if f := peers.Dispatch(c.ID); f != "" && f != domain.Conflict {
			return f
		}
		sale.Status, sale.ShippedDay = "shipped", s.Today
	case "route":
		if sale.Status == "moving" {
			return ""
		}
		if sale.Status != "shipped" {
			return domain.Conflict
		}
		if f := peers.Book(c.ID, o.Buyer, o.Site, o.Units); f != "" {
			return f
		}
		sale.Status = "moving"
	case "prove":
		if sale.Status == "delivered" {
			return ""
		}
		if sale.Status != "moving" {
			return domain.Conflict
		}
		if f := peers.Track(c.ID); f != "" {
			return f
		}
		sale.Status, sale.DeliveredDay = "delivered", s.Today
	case "export":
		if sale.Status == "exported" {
			return ""
		}
		if sale.Status != "delivered" {
			return domain.Conflict
		}
		if f := peers.ImportOrder(c.ID, o.SKU, o.Units, o.Gross, o.Tax); f != "" && f != duplicate {
			return f
		}
		sale.Status = "exported"
	}
	return ""
}
