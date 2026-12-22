package adapter

import (
	"fmt"
	"network/internal/application"
	"network/internal/domain"
)

func presentSupply(view any) string {
	switch v := view.(type) {
	case application.Partner:
		return row(v.Kind, v.Status, v.Limit, v.Days, v.Exposure, v.Arrears)
	case domain.Agreement:
		return row(v.Supplier, v.SKU, v.Price, v.Lot, v.Rate, v.Expiry, v.Status)
	case domain.Plan:
		return row(v.Site, v.SKU, v.Safety, v.Target, v.Free, v.Recommended, v.Observed)
	case domain.Quote:
		return row(v.ID, v.Vendor, v.Gross, v.Tax, v.Arrival)
	case domain.Tender:
		return row(v.Plan, v.Units, v.Deadline, v.Actor, v.Status, v.Winner)
	case domain.Purchase:
		return row(v.Vendor, v.Quote, v.Units, v.Gross, v.Tax, v.Arrival, v.Status, v.Planned, v.Received, v.Invoiced, v.Paid)
	case domain.Consignment:
		return row(v.Purchase, v.Appointment, v.Units, v.Gross, v.Tax, v.Status, v.Arrived, v.Late, v.Clerk, v.Checker)
	case domain.Appointment:
		return row(v.Site, v.Day, v.Capacity, v.Remaining)
	case domain.Quality:
		return row(v.Stocked, v.Late, v.LateUnitDays, v.Outstanding)
	case domain.Invoice:
		return row(v.Consignment, v.SubmittedGross, v.SubmittedTax, v.Due, v.Status, v.Submitter, v.Resolver, v.Approver, v.PaidDay)
	case domain.Aging:
		return row(v.Current, v.Days1to30, v.Days31to60, v.Older, v.Disputed)
	default:
		panic(fmt.Sprintf("unhandled supply view %T", view))
	}
}
