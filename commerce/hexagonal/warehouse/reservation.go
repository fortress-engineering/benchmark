package warehouse

import "network/application"

type Reservation struct {
	Site, SKU string
	Units     int
	Status    string
}

func (i *Inventory) Reserve(id, site, sku string, units int) application.Status {
	if i.Reservations[id] != nil {
		return application.Duplicate
	}
	if units <= 0 {
		return application.Invalid
	}
	f := i.Facilities[site]
	if f == nil {
		return application.Missing
	}
	if f.Status != "open" {
		return "frozen"
	}
	stock := f.Items[sku]
	if stock.free() < units {
		return application.Shortage
	}
	stock.Reserved += units
	f.Items[sku] = stock
	i.Reservations[id] = &Reservation{Site: site, SKU: sku, Units: units, Status: "active"}
	return application.OK
}

func (i *Inventory) Cancel(id string) application.Status   { return i.finish(id, false) }
func (i *Inventory) Dispatch(id string) application.Status { return i.finish(id, true) }

func (i *Inventory) finish(id string, dispatch bool) application.Status {
	r := i.Reservations[id]
	if r == nil {
		return application.Missing
	}
	if r.Status != "active" {
		return application.Conflict
	}
	f := i.Facilities[r.Site]
	stock := f.Items[r.SKU]
	if dispatch {
		if f.Status != "open" {
			return "frozen"
		}
		r.Status = "dispatched"
		stock.Saleable -= r.Units
		f.Space += r.Units
	} else {
		r.Status = "cancelled"
	}
	stock.Reserved -= r.Units
	f.Items[r.SKU] = stock
	return application.OK
}
