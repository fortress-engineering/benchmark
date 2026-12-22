package application

import "network/internal/domain"

type Warehouse struct {
	Sites        map[string]*domain.Facility
	Purchases    map[string]bool
	Receipts     map[string]*domain.Receipt
	Reservations map[string]*domain.Reservation
	Adjustments  map[string]*domain.StockAdjustment
}

func NewWarehouse() *Warehouse {
	return &Warehouse{
		Sites:        make(map[string]*domain.Facility),
		Purchases:    make(map[string]bool),
		Receipts:     make(map[string]*domain.Receipt),
		Reservations: make(map[string]*domain.Reservation),
		Adjustments:  make(map[string]*domain.StockAdjustment),
	}
}

type StockView struct {
	domain.Stock
	Space  int
	Status string
}

func (w *Warehouse) Handle(c Command) Result {
	switch c.Op {
	case "adjustment":
		return read(c.ID, w.Adjustments[c.ID])
	case "adjust":
		return outcome(w.adjust(c))
	case "receipt":
		return read(c.ID, w.Receipts[c.ID])
	case "reservation":
		return read(c.ID, w.Reservations[c.ID])
	case "stock":
		site := w.Sites[c.Site]
		if site == nil {
			return outcome(missing)
		}
		return read(c.SKU, &StockView{site.Items[c.SKU], site.Space(), site.Status})
	}
	return outcome(w.change(c))
}

func (w *Warehouse) adjust(c Command) domain.Fault {
	a := domain.StockAdjustment{
		Site: c.Site, SKU: c.SKU, Before: c.Amount, Reserved: c.Tax, After: c.Units, Actor: c.Actor,
	}
	if prior := w.Adjustments[c.ID]; prior != nil {
		if *prior != a {
			return domain.Conflict
		}
		return ""
	}
	if !a.Valid() {
		return domain.Invalid
	}
	site := w.Sites[c.Site]
	if site == nil {
		return missing
	}
	if f := site.Adjust(a); f != "" {
		return f
	}
	w.Adjustments[c.ID] = &a
	return ""
}

func (w *Warehouse) change(c Command) domain.Fault {
	switch c.Op {
	case "site":
		if w.Sites[c.ID] != nil {
			return duplicate
		}
		if c.Units <= 0 {
			return domain.Invalid
		}
		w.Sites[c.ID] = &domain.Facility{Capacity: c.Units, Status: "open", Items: make(map[string]domain.Stock)}
	case "restrict":
		site := w.Sites[c.ID]
		if site == nil {
			return missing
		}
		return site.Restrict(c.Kind)
	case "dock", "receive", "reserve":
		return w.admit(c)
	case "inspect":
		r := w.Receipts[c.ID]
		if r == nil {
			return missing
		}
		return w.Sites[r.Site].Inspect(r, c.Kind, c.Actor)
	case "cancel", "dispatch":
		r := w.Reservations[c.ID]
		if r == nil {
			return missing
		}
		return w.Sites[r.Site].Finish(r, c.Op == "dispatch")
	case "move":
		if c.Units <= 0 || c.Site == c.Ref {
			return domain.Invalid
		}
		from, to := w.Sites[c.Site], w.Sites[c.Ref]
		if from == nil || to == nil {
			return missing
		}
		return from.Move(to, c.SKU, c.Units)
	default:
		return unknown
	}
	return ""
}

func (w *Warehouse) admit(c Command) domain.Fault {
	intake := domain.Intake{Order: c.Ref, Site: c.Site, SKU: c.SKU, Units: c.Units}
	switch c.Op {
	case "dock":
		if prior := w.Receipts[c.ID]; prior != nil {
			if prior.Intake != intake {
				return domain.Conflict
			}
			return ""
		}
	case "receive":
		if w.Purchases[c.ID] {
			return duplicate
		}
	case "reserve":
		if w.Reservations[c.ID] != nil {
			return duplicate
		}
	}
	if c.Units <= 0 {
		return domain.Invalid
	}
	site := w.Sites[c.Site]
	if site == nil {
		return missing
	}
	if c.Op == "reserve" {
		r := &domain.Reservation{Site: c.Site, SKU: c.SKU, Units: c.Units}
		if f := site.Reserve(r); f != "" {
			return f
		}
		w.Reservations[c.ID] = r
		return ""
	}
	if f := site.Admit(c.SKU, c.Units, c.Op == "dock"); f != "" {
		return f
	}
	if c.Op == "dock" {
		w.Receipts[c.ID] = &domain.Receipt{Intake: intake, Status: "pending"}
	} else {
		w.Purchases[c.ID] = true
	}
	return ""
}
