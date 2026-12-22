package application

import "network/internal/domain"

// A private warehouse ID has exactly one issuer and cannot be cancelled.
// Duplicate reservations and terminal dispatches therefore acknowledge
// this same withdrawal after a lost response.
func holdRentalStock(stock RentalStock, id, site, sku string, units int) domain.Fault {
	if f := stock.Reserve(id, site, sku, units); f != duplicate {
		return f
	}
	return ""
}

func dispatchRentalStock(stock RentalStock, id string) domain.Fault {
	if f := stock.Dispatch(id); f != domain.Conflict {
		return f
	}
	return ""
}

func (r *Rental) register(c Command, stock RentalStock) domain.Fault {
	id := c.ID
	switch c.Op {
	case "class":
		if r.Classes[id] != nil {
			return duplicate
		}
		class := &domain.AssetClass{SKU: c.SKU, Life: c.Units, Cost: c.Amount, Interval: c.Day, Salvage: c.Tax}
		if !class.Valid() {
			return domain.Invalid
		}
		r.Classes[id] = class
		return ""
	case "acquire":
		if r.Assets[id] != nil {
			return duplicate
		}
		if r.Classes[c.Ref] == nil {
			return missing
		}
		r.Assets[id] = &domain.Asset{Class: c.Ref, Site: c.Site, Custodian: c.Actor, Acquired: r.Today, Status: "requested"}
		return ""
	case "snapshot":
		if r.Snapshots[id] != nil {
			return duplicate
		}
		s := &domain.CapitalSnapshot{Site: c.Site, Day: r.Today}
		for _, a := range r.Assets {
			s.Include(*a, *r.Classes[a.Class])
		}
		r.Snapshots[id] = s
		return ""
	}
	a := r.Assets[id]
	if a == nil {
		return missing
	}
	switch c.Op {
	case "reserve":
		if a.Status == "held" {
			return ""
		}
		if a.Status != "requested" {
			return domain.Conflict
		}
		if f := holdRentalStock(stock, id, a.Site, r.Classes[a.Class].SKU, 1); f != "" {
			return f
		}
		a.Status = "held"
	case "commission":
		if a.Status == "available" {
			return ""
		}
		if a.Status != "held" {
			return domain.Conflict
		}
		if f := dispatchRentalStock(stock, id); f != "" {
			return f
		}
		a.CommissionOn(r.Today)
	case "retire":
		busy := r.Bookings.Busy(domain.RentalPeriod{Start: 1, End: domain.LastRentalDay}, "")
		return a.Retire(c.Actor, busy[id], c.Amount, r.Today)
	}
	return ""
}
