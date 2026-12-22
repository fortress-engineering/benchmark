package adapter

import (
	"fmt"
	"network/internal/application"
	"network/internal/domain"
)

func presentRental(result application.Result, version int) map[string]string {
	rows := make(map[string]string)
	switch v := result.View.(type) {
	case application.RentalSchedule:
		for id, b := range v {
			rows[id] = row(b.Start, b.End, b.Status)
		}
	case application.RentalLiens:
		for id, d := range v {
			rows[id] = row(d.Owed, d.Days)
		}
	default:
		rows[result.Key] = rentalRow(v, version)
	}
	return rows
}

func rentalRow(view any, version int) string {
	switch v := view.(type) {
	case domain.Asset:
		base := row(v.Class, v.Site, v.Custodian, v.Status, v.Commission)
		if version == 1 {
			return base
		}
		return row(base, v.LastInspection, v.Meter, v.DisposalDay)
	case domain.AssetValue:
		return row(v.Cost, v.Accumulated, v.Book(), v.Disposal, v.Gain)
	case domain.CapitalSnapshot:
		return row(v.Site, v.Day, v.InService, v.Cost, v.Accumulated, v.Cost-v.Accumulated, v.TotalGain)
	case domain.Renter:
		return row(v.Buyer, v.Insurance, v.Ceiling, v.Escrow, v.Held, v.Available(), v.Owed)
	case domain.RentalOption:
		return row(v.Asset, v.Meter, v.End, v.Security)
	case domain.Booking:
		return row(v.Asset, v.Tariff, v.Renter, v.Start, v.End, v.Security, v.Status, v.Picked, v.Returned)
	case domain.RentalInvoice:
		base := row(v.Hire, v.Late, v.Usage, v.Damage, v.Total(), v.Applied)
		if version == 1 {
			return base
		}
		return row(base, v.Paid, v.Owed())
	case domain.AssetRepair:
		return row(v.Asset, v.SKU, v.Units, v.Labor, v.Technician, v.Status, v.Inspector)
	case domain.AssetPerformance:
		return row(v.Billed, v.Collected, v.Transferred, v.ServiceCost, v.Depreciation, v.Net())
	default:
		panic(fmt.Sprintf("unhandled rental view %T", view))
	}
}
