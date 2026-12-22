package sales

import "network/application"

func (o *Office) Route(id string, c Carrier) application.Status {
	s := o.Sales[id]
	if s == nil {
		return application.Missing
	}
	if s.Status == "moving" {
		return application.OK
	}
	if s.Status != "shipped" {
		return application.Conflict
	}
	f := o.Offers[s.Offer]
	if status := c.Book(id, f.Buyer, f.Site, f.Units); status != application.OK {
		return status
	}
	s.Status = "moving"
	return application.OK
}

func (o *Office) Prove(id string, c Carrier) application.Status {
	s := o.Sales[id]
	if s == nil {
		return application.Missing
	}
	if s.Status == "delivered" {
		return application.OK
	}
	if s.Status != "moving" {
		return application.Conflict
	}
	if status := c.Track(id); status != application.OK {
		return status
	}
	s.Status, s.DeliveredDay = "delivered", o.Today
	return application.OK
}

func (o *Office) Export(id string, m Aftercare) application.Status {
	s := o.Sales[id]
	if s == nil {
		return application.Missing
	}
	if s.Status == "exported" {
		return application.OK
	}
	if s.Status != "delivered" {
		return application.Conflict
	}
	f := o.Offers[s.Offer]
	if status := m.Import(id, f.SKU, f.Units, f.Gross, f.Tax); status != application.OK && status != application.Duplicate {
		return status
	}
	s.Status = "exported"
	return application.OK
}
