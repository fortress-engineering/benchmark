package domain

type Stock struct {
	Saleable, Reserved, Quarantine, Scrapped int
}

func (s Stock) Free() int { return s.Saleable - s.Reserved }

type Facility struct {
	Capacity, Occupied int
	Status             string
	Items              map[string]Stock
}

func (f Facility) Space() int { return f.Capacity - f.Occupied }

func (f *Facility) Restrict(status string) Fault {
	if status != "open" && status != "frozen" {
		return Invalid
	}
	f.Status = status
	return ""
}
func (f *Facility) Admit(sku string, units int, quarantine bool) Fault {
	if units <= 0 {
		return Invalid
	}
	if f.Status != "open" {
		return "frozen"
	}
	if units > f.Space() {
		return "capacity"
	}
	item := f.Items[sku]
	if quarantine {
		item.Quarantine += units
	} else {
		item.Saleable += units
	}
	f.Items[sku] = item
	f.Occupied += units
	return ""
}

func (f *Facility) Inspect(r *Receipt, decision, actor string) Fault {
	if r.Status != "pending" {
		return Conflict
	}
	item := f.Items[r.SKU]
	switch decision {
	case "release":
		item.Saleable += r.Units
	case "scrap":
		item.Scrapped += r.Units
		f.Occupied -= r.Units
	default:
		return Invalid
	}
	item.Quarantine -= r.Units
	f.Items[r.SKU] = item
	r.Status, r.Inspector = decision, actor
	return ""
}

type Reservation struct {
	Site, SKU string
	Units     int
	Status    string
}

func (f *Facility) Reserve(r *Reservation) Fault {
	if r.Units <= 0 {
		return Invalid
	}
	if f.Status != "open" {
		return "frozen"
	}
	item := f.Items[r.SKU]
	if r.Units > item.Free() {
		return Shortage
	}
	item.Reserved += r.Units
	f.Items[r.SKU] = item
	r.Status = "active"
	return ""
}

func (f *Facility) Finish(r *Reservation, dispatch bool) Fault {
	if r.Status != "active" {
		return Conflict
	}
	item := f.Items[r.SKU]
	if dispatch {
		if f.Status != "open" {
			return "frozen"
		}
		item.Saleable -= r.Units
		f.Occupied -= r.Units
		r.Status = "dispatched"
	} else {
		r.Status = "cancelled"
	}
	item.Reserved -= r.Units
	f.Items[r.SKU] = item
	return ""
}

func (f *Facility) Move(to *Facility, sku string, units int) Fault {
	if units <= 0 || f == to {
		return Invalid
	}
	if f.Status != "open" || to.Status != "open" {
		return "frozen"
	}
	item := f.Items[sku]
	if units > item.Free() {
		return Shortage
	}
	if fault := to.Admit(sku, units, false); fault != "" {
		return fault
	}
	item.Saleable -= units
	f.Items[sku] = item
	f.Occupied -= units
	return ""
}
