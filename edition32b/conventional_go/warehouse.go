package main

import "network/wire"

type warehouseState struct {
	Adjustments  map[string]adjustment
	Sites        map[string]*facility
	Purchases    map[string]lot
	Receipts     map[string]*receipt
	Reservations map[string]*reservation
}

type facility struct {
	Status             string
	Capacity, Occupied int
	Inventory          map[string]*stock
}

type stock struct {
	Saleable, Reserved, Quarantine, Scrapped int
}

type lot struct {
	Site, SKU string
	Units     int
}

type receipt struct {
	Lot                lot
	Ref, Status, Actor string
}

type reservation struct {
	Lot    lot
	Status string
}

func warehouse(previous []byte, c wire.Command, _ wire.Call) ([]byte, wire.Result) {
	w := &warehouseState{
		Adjustments:  make(map[string]adjustment),
		Sites:        make(map[string]*facility),
		Purchases:    make(map[string]lot),
		Receipts:     make(map[string]*receipt),
		Reservations: make(map[string]*reservation),
	}
	restore(previous, w)
	return commit(previous, w, w.execute(c))
}

func (w *warehouseState) execute(c wire.Command) wire.Result {
	switch c.Op {
	case "adjust", "adjustment":
		return w.adjust(c)
	case "site":
		if w.Sites[c.ID] != nil {
			return result("duplicate")
		}
		if c.Units <= 0 {
			return result("invalid")
		}
		w.Sites[c.ID] = &facility{
			Status: "open", Capacity: c.Units, Inventory: make(map[string]*stock),
		}
	case "restrict":
		site := w.Sites[c.ID]
		if site == nil {
			return result("missing")
		}
		if c.Kind != "open" && c.Kind != "frozen" {
			return result("invalid")
		}
		site.Status = c.Kind
	case "receive", "dock":
		return w.intake(c)
	case "inspect":
		return w.inspect(c)
	case "receipt":
		r := w.Receipts[c.ID]
		if r == nil {
			return result("missing")
		}
		return row(c.ID, r.Ref, r.Lot.Site, r.Lot.SKU, r.Lot.Units, r.Status, r.Actor)
	case "reserve":
		return w.reserve(c)
	case "cancel", "dispatch", "reservation":
		return w.handleReservation(c)
	case "move":
		return w.move(c)
	case "stock":
		site := w.Sites[c.Site]
		if site == nil {
			return result("missing")
		}
		item := site.item(c.SKU)
		return row(c.SKU, item.Saleable, item.Reserved, item.Quarantine, item.Scrapped,
			site.Capacity-site.Occupied, site.Status)
	default:
		return result("unknown")
	}
	return result("ok")
}

func (s *facility) item(sku string) *stock {
	if s.Inventory[sku] == nil {
		s.Inventory[sku] = new(stock)
	}
	return s.Inventory[sku]
}

func (w *warehouseState) intake(c wire.Command) wire.Result {
	incoming := lot{Site: c.Site, SKU: c.SKU, Units: c.Units}
	if c.Op == "dock" {
		// A retry may follow inspection or a facility freeze.
		if r := w.Receipts[c.ID]; r != nil {
			if r.Lot == incoming && r.Ref == c.Ref {
				return result("ok")
			}
			return result("conflict")
		}
	} else if _, exists := w.Purchases[c.ID]; exists {
		return result("duplicate")
	}
	if c.Units <= 0 {
		return result("invalid")
	}
	site := w.Sites[c.Site]
	if site == nil {
		return result("missing")
	}
	if site.Status == "frozen" {
		return result("frozen")
	}
	if site.Occupied+c.Units > site.Capacity {
		return result("capacity")
	}
	site.Occupied += c.Units
	item := site.item(c.SKU)
	if c.Op == "dock" {
		item.Quarantine += c.Units
		w.Receipts[c.ID] = &receipt{Lot: incoming, Ref: c.Ref, Status: "pending"}
	} else {
		item.Saleable += c.Units
		w.Purchases[c.ID] = incoming
	}
	return result("ok")
}

func (w *warehouseState) inspect(c wire.Command) wire.Result {
	r := w.Receipts[c.ID]
	if r == nil {
		return result("missing")
	}
	if r.Status != "pending" {
		return result("conflict")
	}
	if c.Kind != "release" && c.Kind != "scrap" {
		return result("invalid")
	}
	site := w.Sites[r.Lot.Site]
	item := site.item(r.Lot.SKU)
	item.Quarantine -= r.Lot.Units
	if c.Kind == "release" {
		item.Saleable += r.Lot.Units
	} else {
		item.Scrapped += r.Lot.Units
		site.Occupied -= r.Lot.Units
	}
	r.Status, r.Actor = c.Kind, c.Actor
	return result("ok")
}

func (w *warehouseState) reserve(c wire.Command) wire.Result {
	if w.Reservations[c.ID] != nil {
		return result("duplicate")
	}
	if c.Units <= 0 {
		return result("invalid")
	}
	site := w.Sites[c.Site]
	if site == nil {
		return result("missing")
	}
	if site.Status == "frozen" {
		return result("frozen")
	}
	item := site.item(c.SKU)
	if c.Units > item.Saleable-item.Reserved {
		return result("shortage")
	}
	item.Reserved += c.Units
	w.Reservations[c.ID] = &reservation{
		Lot: lot{Site: c.Site, SKU: c.SKU, Units: c.Units}, Status: "active",
	}
	return result("ok")
}

func (w *warehouseState) handleReservation(c wire.Command) wire.Result {
	r := w.Reservations[c.ID]
	if r == nil {
		return result("missing")
	}
	if c.Op == "reservation" {
		return row(c.ID, r.Lot.Site, r.Lot.SKU, r.Lot.Units, r.Status)
	}
	if r.Status != "active" {
		return result("conflict")
	}
	site := w.Sites[r.Lot.Site]
	item := site.item(r.Lot.SKU)
	if c.Op == "dispatch" {
		if site.Status == "frozen" {
			return result("frozen")
		}
		r.Status = "dispatched"
		item.Saleable -= r.Lot.Units
		site.Occupied -= r.Lot.Units
	} else {
		r.Status = "cancelled"
	}
	item.Reserved -= r.Lot.Units
	return result("ok")
}

func (w *warehouseState) move(c wire.Command) wire.Result {
	if c.Units <= 0 || c.Site == c.Ref {
		return result("invalid")
	}
	from, to := w.Sites[c.Site], w.Sites[c.Ref]
	if from == nil || to == nil {
		return result("missing")
	}
	if from.Status == "frozen" || to.Status == "frozen" {
		return result("frozen")
	}
	item := from.item(c.SKU)
	if c.Units > item.Saleable-item.Reserved {
		return result("shortage")
	}
	if to.Occupied+c.Units > to.Capacity {
		return result("capacity")
	}
	item.Saleable -= c.Units
	from.Occupied -= c.Units
	to.item(c.SKU).Saleable += c.Units
	to.Occupied += c.Units
	return result("ok")
}
