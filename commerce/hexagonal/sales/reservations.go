package sales

import "network/application"

func (o *Office) Allocate(id string, w Warehouse) application.Status {
	s := o.Sales[id]
	if s == nil {
		return application.Missing
	}
	if s.Status == "reserved" {
		return application.OK
	}
	if s.Status != "committed" {
		return application.Conflict
	}
	f := o.Offers[s.Offer]
	if status := w.Reserve(id, f.Site, f.SKU, f.Units); status != application.OK && status != application.Duplicate {
		return status
	}
	s.Status = "reserved"
	return application.OK
}

func (o *Office) Recall(id, actor string) application.Status {
	return o.decide(id, actor, "recalling")
}

func (o *Office) Pick(id, actor string) application.Status {
	return o.decide(id, actor, "picking")
}

func (o *Office) decide(id, actor, next string) application.Status {
	s := o.Sales[id]
	if s == nil {
		return application.Missing
	}
	if s.Status != "reserved" {
		return application.Conflict
	}
	if actor == s.Actor {
		return application.Forbidden
	}
	s.Status = next
	if next == "picking" {
		s.Picker = actor
	}
	return application.OK
}

func (o *Office) Cancel(id string, w Warehouse) application.Status {
	s := o.Sales[id]
	if s == nil {
		return application.Missing
	}
	if s.Status == "cancelled" {
		return application.OK
	}
	if s.Status != "recalling" {
		return application.Conflict
	}
	if status := w.Cancel(id); status != application.OK && status != application.Conflict {
		return status
	}
	o.releaseCommitment(o.Offers[s.Offer])
	s.Status = "cancelled"
	return application.OK
}

func (o *Office) Ship(id string, w Warehouse) application.Status {
	s := o.Sales[id]
	if s == nil {
		return application.Missing
	}
	if s.Status == "shipped" {
		return application.OK
	}
	if s.Status != "picking" {
		return application.Conflict
	}
	if status := w.Dispatch(id); status != application.OK && status != application.Conflict {
		return status
	}
	s.Status, s.ShippedDay = "shipped", o.Today
	return application.OK
}
