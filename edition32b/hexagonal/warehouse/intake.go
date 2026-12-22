package warehouse

import "network/application"

type Delivery struct {
	Ref, Site, SKU string
	Units          int
}

type Receipt struct {
	Delivery
	Status, Inspector string
}

func (i *Inventory) admit(site string, units int) (*Facility, application.Status) {
	if units <= 0 {
		return nil, application.Invalid
	}
	f := i.Facilities[site]
	if f == nil {
		return nil, application.Missing
	}
	if f.Status != "open" {
		return nil, "frozen"
	}
	if f.Space < units {
		return nil, "capacity"
	}
	return f, application.OK
}

func (i *Inventory) Receive(id, site, sku string, units int) application.Status {
	if i.Purchases[id] {
		return application.Duplicate
	}
	f, status := i.admit(site, units)
	if status != application.OK {
		return status
	}
	stock := f.Items[sku]
	stock.Saleable += units
	f.Items[sku] = stock
	f.Space -= units
	i.Purchases[id] = true
	return application.OK
}

func (i *Inventory) Dock(id string, delivery Delivery) application.Status {
	if old := i.Docks[id]; old != nil {
		if old.Delivery != delivery {
			return application.Conflict
		}
		return application.OK
	}
	f, status := i.admit(delivery.Site, delivery.Units)
	if status != application.OK {
		return status
	}
	stock := f.Items[delivery.SKU]
	stock.Quarantine += delivery.Units
	f.Items[delivery.SKU] = stock
	f.Space -= delivery.Units
	i.Docks[id] = &Receipt{Delivery: delivery, Status: "pending"}
	return application.OK
}

func (i *Inventory) Inspect(id, decision, actor string) application.Status {
	receipt := i.Docks[id]
	if receipt == nil {
		return application.Missing
	}
	if receipt.Status != "pending" {
		return application.Conflict
	}
	f := i.Facilities[receipt.Site]
	stock := f.Items[receipt.SKU]
	switch decision {
	case "release":
		stock.Saleable += receipt.Units
	case "scrap":
		stock.Scrapped += receipt.Units
		f.Space += receipt.Units
	default:
		return application.Invalid
	}
	stock.Quarantine -= receipt.Units
	f.Items[receipt.SKU] = stock
	receipt.Status, receipt.Inspector = decision, actor
	return application.OK
}
