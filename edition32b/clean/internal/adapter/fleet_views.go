package adapter

import (
	"fmt"
	"network/internal/domain"
	"strings"
)

func presentFleet(view any, version int) string {
	switch v := view.(type) {
	case domain.Route:
		return row(v.Days, v.Toll, v.Distance, strings.Join(v.Lanes, ","))
	case domain.DriverSchedule:
		return row(v.Kind, v.Expiry, v.Allowance, v.Peak, v.Next)
	case domain.Journey:
		base := row(v.Lane, v.Truck, v.Driver, v.Planned, v.Due, v.Status)
		if version == 1 {
			return base
		}
		return row(base, v.Weight, v.Departed, v.Arrived, v.Receiver)
	case domain.Climate:
		return row(v.Samples, len(v.Days), v.Excursions, v.Min, v.Max)
	case domain.Handling:
		return row(v.Capacity, v.Unloaded, v.Remaining())
	case domain.Cargo:
		return row(v.Trip, v.SKU, v.Units, v.Weight(), v.Status, v.Damaged, v.Accepted, v.Discharge, v.Checker, v.Decision)
	case domain.CargoCost:
		return row(v.Freight, v.LostValue, v.LateDays, v.DelayPenalty, v.Exposure())
	case domain.Economics:
		return row(v.Freight, v.Exposure, v.Filed, v.Recovered, v.NetCost())
	case domain.FreightStatement:
		base := row(v.Terminal, v.Day, v.Count, v.Freight, v.Exposure)
		if version == 1 {
			return base
		}
		return row(base, v.Filed, v.Recovered, v.NetCost())
	default:
		panic(fmt.Sprintf("unhandled fleet view %T", view))
	}
}
