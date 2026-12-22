package application

import "network/internal/domain"

func (f *Fleet) book(c Command) domain.Fault {
	if f.Cargo[c.ID] != nil {
		return duplicate
	}
	j := f.Trips[c.Ref]
	if j == nil {
		return missing
	}
	l := f.Lanes[j.Lane]
	cargo := &domain.Cargo{Trip: c.Ref, SKU: c.SKU, Kind: c.Kind, Units: c.Units, PieceWeight: c.Amount, Price: c.Tax, Promised: c.Day}
	if err := j.Book(cargo, f.Terminals[l.Origin], f.Terminals[l.Destination], *f.Vehicles[j.Truck]); err != "" {
		return err
	}
	f.Cargo[c.ID] = cargo
	return ""
}

func (f *Fleet) custody(c Command, stock FreightStock) domain.Fault {
	load := f.Cargo[c.ID]
	if load == nil {
		return missing
	}
	j := f.Trips[load.Trip]
	lane := f.Lanes[j.Lane]
	switch c.Op {
	case "cancel":
		return j.Cancel(load)
	case "commit":
		return load.Commit()
	case "unload":
		return load.Unload(j, f.Terminals[lane.Destination], f.Today, c.Actor, c.Units)
	case "test":
		return load.Test(j, c.Actor, c.Kind)
	// Only fleet can operate on these warehouse identifiers. After commit
	// the reservation can never be cancelled or its terms changed.
	case "reserve":
		if load.Status == "held" {
			return ""
		}
		if load.Status != "committed" {
			return domain.Conflict
		}
		if err := stock.Reserve(c.ID, lane.Origin, load.SKU, load.Units); err != "" && err != duplicate {
			return err
		}
		load.Status = "held"
	case "load":
		if load.Status == "loaded" {
			return ""
		}
		if load.Status != "held" {
			return domain.Conflict
		}
		if err := stock.Dispatch(c.ID); err != "" && err != domain.Conflict {
			return err
		}
		load.Status = "loaded"
	case "receive":
		if load.Status == "stocked" {
			return ""
		}
		if load.Status != "inspected" {
			return domain.Conflict
		}
		if err := stock.Receive(c.ID, lane.Destination, load.SKU, load.Accepted); err != "" && err != duplicate {
			return err
		}
		load.Status = "stocked"
	default:
		return unknown
	}
	return ""
}
