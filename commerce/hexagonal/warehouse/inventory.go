package warehouse

import "network/application"

type Inventory struct {
	Adjustments  map[string]Adjustment
	Facilities   map[string]*Facility
	Purchases    map[string]bool
	Docks        map[string]*Receipt
	Reservations map[string]*Reservation
}

func New() *Inventory {
	return &Inventory{
		Adjustments:  make(map[string]Adjustment),
		Facilities:   make(map[string]*Facility),
		Purchases:    make(map[string]bool),
		Docks:        make(map[string]*Receipt),
		Reservations: make(map[string]*Reservation),
	}
}

type Facility struct {
	Space  int
	Status string
	Items  map[string]Stock
}

type Stock struct {
	Saleable, Reserved, Quarantine, Scrapped int
}

func (s Stock) free() int { return s.Saleable - s.Reserved }

func (i *Inventory) Open(id string, capacity int) application.Status {
	if i.Facilities[id] != nil {
		return application.Duplicate
	}
	if capacity <= 0 {
		return application.Invalid
	}
	i.Facilities[id] = &Facility{Space: capacity, Status: "open", Items: make(map[string]Stock)}
	return application.OK
}

func (i *Inventory) Restrict(id, status string) application.Status {
	f := i.Facilities[id]
	if f == nil {
		return application.Missing
	}
	if status != "open" && status != "frozen" {
		return application.Invalid
	}
	f.Status = status
	return application.OK
}

func (i *Inventory) Move(from, to, sku string, units int) application.Status {
	if units <= 0 || from == to {
		return application.Invalid
	}
	src, dst := i.Facilities[from], i.Facilities[to]
	if src == nil || dst == nil {
		return application.Missing
	}
	if src.Status != "open" || dst.Status != "open" {
		return "frozen"
	}
	a, b := src.Items[sku], dst.Items[sku]
	if a.free() < units {
		return application.Shortage
	}
	if dst.Space < units {
		return "capacity"
	}
	a.Saleable -= units
	src.Space += units
	b.Saleable += units
	dst.Space -= units
	src.Items[sku], dst.Items[sku] = a, b
	return application.OK
}
