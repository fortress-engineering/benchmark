package host

import (
	"network/application"
	"network/warehouse"
	"network/wire"
)

func Warehouse(store application.Repository[warehouse.Inventory], c wire.Command) wire.Result {
	switch c.Op {
	case "adjustment":
		a, ok := store.Load().Adjustments[c.ID]
		if !ok {
			return reply(application.Missing)
		}
		return row(c.ID, a.Site, a.SKU, a.Before, a.Reserved, a.After, a.Actor)
	case "receipt":
		r := store.Load().Docks[c.ID]
		if r == nil {
			return reply(application.Missing)
		}
		return row(c.ID, r.Ref, r.Site, r.SKU, r.Units, r.Status, r.Inspector)
	case "stock":
		f := store.Load().Facilities[c.Site]
		if f == nil {
			return reply(application.Missing)
		}
		s := f.Items[c.SKU]
		return row(c.SKU, s.Saleable, s.Reserved, s.Quarantine, s.Scrapped, f.Space, f.Status)
	case "reservation":
		r := store.Load().Reservations[c.ID]
		if r == nil {
			return reply(application.Missing)
		}
		return row(c.ID, r.Site, r.SKU, r.Units, r.Status)
	}
	return reply(application.Update(store, func(i *warehouse.Inventory) application.Status {
		switch c.Op {
		case "adjust":
			return i.Adjust(c.ID, warehouse.Adjustment{Site: c.Site, SKU: c.SKU, Before: c.Amount, Reserved: c.Tax, After: c.Units, Actor: c.Actor})
		case "site":
			return i.Open(c.ID, c.Units)
		case "restrict":
			return i.Restrict(c.ID, c.Kind)
		case "receive":
			return i.Receive(c.ID, c.Site, c.SKU, c.Units)
		case "dock":
			return i.Dock(c.ID, warehouse.Delivery{Ref: c.Ref, Site: c.Site, SKU: c.SKU, Units: c.Units})
		case "inspect":
			return i.Inspect(c.ID, c.Kind, c.Actor)
		case "reserve":
			return i.Reserve(c.ID, c.Site, c.SKU, c.Units)
		case "cancel":
			return i.Cancel(c.ID)
		case "dispatch":
			return i.Dispatch(c.ID)
		case "move":
			return i.Move(c.Site, c.Ref, c.SKU, c.Units)
		default:
			return application.Unknown
		}
	}))
}
