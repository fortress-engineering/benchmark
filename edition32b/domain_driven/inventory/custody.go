package inventory

import "network/decision"

type Delivery struct {
	Site, SKU string
	Units     int
}
type ReturnLoad struct {
	Order string
	Delivery
}
type Receipt struct {
	ReturnLoad
	Status, Inspector string
}
type Reservation struct {
	Delivery
	Status string
}

// Custody enforces uniqueness across sites. Cross-site writes run within
// the same warehouse transaction, including both ends of every move.
type Custody struct {
	Sites        map[string]*Facility
	Purchases    map[string]Delivery
	Receipts     map[string]*Receipt
	Reservations map[string]*Reservation
	Adjustments  map[string]Adjustment
}

func New() Custody {
	return Custody{
		Sites:        make(map[string]*Facility),
		Purchases:    make(map[string]Delivery),
		Receipts:     make(map[string]*Receipt),
		Reservations: make(map[string]*Reservation),
		Adjustments:  make(map[string]Adjustment),
	}
}

func (w Custody) Open(id string, capacity int) decision.Code {
	if w.Sites[id] != nil {
		return decision.Duplicate
	}
	if capacity <= 0 {
		return decision.Invalid
	}
	w.Sites[id] = &Facility{Capacity: capacity, Status: "open", Stock: make(map[string]Stock)}
	return decision.OK
}

func (w Custody) Receive(id string, load Delivery) decision.Code {
	if _, ok := w.Purchases[id]; ok {
		return decision.Duplicate
	}
	if d := w.Sites[load.Site].admit(load.SKU, load.Units, false); d != decision.OK {
		return d
	}
	w.Purchases[id] = load
	return decision.OK
}

func (w Custody) Dock(id string, load ReturnLoad) decision.Code {
	if r := w.Receipts[id]; r != nil {
		if r.ReturnLoad != load {
			return decision.Conflict
		}
		return decision.OK
	}
	if d := w.Sites[load.Site].admit(load.SKU, load.Units, true); d != decision.OK {
		return d
	}
	w.Receipts[id] = &Receipt{ReturnLoad: load, Status: "pending"}
	return decision.OK
}

func (w Custody) Inspect(id, disposition, inspector string) decision.Code {
	r := w.Receipts[id]
	if r == nil {
		return decision.Missing
	}
	if r.Status != "pending" {
		return decision.Conflict
	}
	if disposition != "release" && disposition != "scrap" {
		return decision.Invalid
	}
	w.Sites[r.Site].dispose(r.SKU, r.Units, disposition)
	r.Status, r.Inspector = disposition, inspector
	return decision.OK
}

func (w Custody) Reserve(id string, load Delivery) decision.Code {
	if w.Reservations[id] != nil {
		return decision.Duplicate
	}
	if d := w.Sites[load.Site].hold(load.SKU, load.Units); d != decision.OK {
		return d
	}
	w.Reservations[id] = &Reservation{Delivery: load, Status: "active"}
	return decision.OK
}

func (w Custody) Finish(id string, dispatch bool) decision.Code {
	r := w.Reservations[id]
	if r == nil {
		return decision.Missing
	}
	if r.Status != "active" {
		return decision.Conflict
	}
	if d := w.Sites[r.Site].consumeHold(r.SKU, r.Units, dispatch); d != decision.OK {
		return d
	}
	r.Status = "cancelled"
	if dispatch {
		r.Status = "dispatched"
	}
	return decision.OK
}

func (w Custody) Move(load Delivery, destination string) decision.Code {
	if load.Units <= 0 || load.Site == destination {
		return decision.Invalid
	}
	src, dst := w.Sites[load.Site], w.Sites[destination]
	if src == nil || dst == nil {
		return decision.Missing
	}
	if src.Status != "open" || dst.Status != "open" {
		return "frozen"
	}
	s := src.Stock[load.SKU]
	if load.Units > s.Free() {
		return "shortage"
	}
	if d := dst.admit(load.SKU, load.Units, false); d != decision.OK {
		return d
	}
	s.Saleable -= load.Units
	src.Stock[load.SKU] = s
	return decision.OK
}
