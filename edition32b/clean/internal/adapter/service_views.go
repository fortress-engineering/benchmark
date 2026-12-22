package adapter

import (
	"fmt"
	"network/internal/domain"
)

func presentService(view any, version int) string {
	switch v := view.(type) {
	case domain.Device:
		return row(v.Order, v.Policy, v.Owner, v.Start, v.Expiry, v.Status, v.Claims, v.Remaining, v.OpenTicket)
	case domain.Bulletin:
		return row(v.SKU, v.Site, v.End, v.Status, v.AppliedCount)
	case domain.Ticket:
		covered := 0
		if v.Covered {
			covered = 1
		}
		base := row(v.Device, v.Owner, v.Site, v.Opened, v.Recall, covered, v.Status)
		if version == 1 {
			return base
		}
		return row(base, v.Technician, v.Visit, v.ClosedDay)
	case domain.Estimate:
		return row(v.Total, v.Benefit, v.Due())
	case domain.Shift:
		return row(v.Site, v.Day, v.Technician, v.Capacity, v.Remaining)
	case domain.Component:
		return row(v.Ticket, v.SKU, v.Units, v.Price, v.Status)
	case domain.RepairInvoice:
		return row(v.Total, v.Benefit, v.Paid, v.Balance, v.Approved, v.WriteOff)
	case domain.RepairClaim:
		return row(v.Ticket, v.Benefit, v.Approved, v.Status, v.Filer, v.Assessor)
	case domain.ServiceReport:
		base := row(v.Day, v.Count, v.Charges, v.Benefit, v.Paid, v.Outstanding)
		if version == 1 {
			return base
		}
		return row(base, v.Unsettled, v.Recovered, v.WrittenOff)
	default:
		panic(fmt.Sprintf("unhandled service view %T", view))
	}
}
