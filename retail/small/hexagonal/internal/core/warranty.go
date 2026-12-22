package core

import "orders/internal/trade"

type WarrantyRegister interface {
	SaveWarranty(string, trade.Warranty)
}

func (s service) warranty(op string, w trade.Input, d State) string {
	entry, exists := d.Warranties[w.Key]
	if op == "warrant" {
		order, found := d.Orders[w.ID]
		switch {
		case !found:
			return "missing"
		case order.Status != "shipped":
			return "conflict"
		case w.Key == "" || w.Actor == "":
			return "invalid"
		case exists:
			return "duplicate"
		case w.Day <= d.Day || w.Day > 365000:
			return "invalid"
		}
		available := order.Units
		for _, prior := range d.Warranties {
			// Expiry limits validation only. Even a replacement consumes units.
			if prior.Order == w.ID && prior.Status != "void" {
				available -= prior.Units
			}
		}
		if w.Units < 1 || w.Units > available {
			return "capacity"
		}
		entry = trade.Warranty{Order: w.ID, Clerk: w.Actor, Units: w.Units, Until: w.Day, Status: "open"}
	} else {
		if !exists {
			return "missing"
		}
		shipped := d.Orders[entry.Order].Status == "shipped"
		switch op {
		case "validate":
			if entry.Status != "open" || !shipped {
				return "conflict"
			}
			if d.Day > entry.Until {
				return "expired"
			}
			if w.Actor == "" || w.Actor == entry.Clerk {
				return "forbidden"
			}
			entry.Agent, entry.Status = w.Actor, "approved"
		case "replace":
			if entry.Status != "approved" || !shipped {
				return "conflict"
			}
			if w.Units != entry.Units {
				return "mismatch"
			}
			entry.Status = "replaced"
		case "withdraw":
			if entry.Status != "open" && entry.Status != "approved" {
				return "conflict"
			}
			entry.Status = "void"
		}
	}
	s.store.SaveWarranty(w.Key, entry)
	return "ok"
}
