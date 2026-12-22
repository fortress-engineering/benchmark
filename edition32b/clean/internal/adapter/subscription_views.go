package adapter

import (
	"fmt"
	"network/internal/application"
	"network/internal/domain"
)

func presentSubscription(view any, version int) string {
	switch v := view.(type) {
	case domain.MeteredPrice:
		return row(v.Flat, v.IncludedUsed, v.Excess, v.Variable, v.Tax, v.Total())
	case domain.Subscription:
		stop := 0
		if v.Stop {
			stop = 1
		}
		base := row(v.Device, v.Order, v.Owner, v.Status, v.Plan, v.Next, stop, v.Cycle)
		if version == 1 {
			return base
		}
		return row(base, v.Start, v.End)
	case domain.MeterReading:
		return row(v.Contract, v.Cycle, v.Day, v.Original, v.Adjusted)
	case domain.CycleInvoice:
		base := row(v.Contract, v.Cycle, v.Start, v.End, v.Units, v.Price.Total(), v.Due)
		if version == 1 {
			return base
		}
		return row(base, v.Paid, v.Credit, v.Balance(), v.Status)
	case application.WalletView:
		return row(v.Deposited, v.Applied, v.Deposited-v.Applied, v.Owed, v.Overdue)
	case domain.InvoiceDispute:
		return row(v.Invoice, v.Owner, v.Requested, v.Status, v.Credit, v.Resolver)
	case domain.CycleEarnings:
		return row(v.Flat, v.Variable, v.Tax, v.Credit, v.Net())
	case domain.SubscriptionReport:
		base := row(v.Owner, v.Day, v.Cycles, v.Gross, v.Credit, v.Paid)
		if version == 1 {
			return base
		}
		return row(base, v.PendingCash, v.Exported, v.Owed)
	default:
		panic(fmt.Sprintf("unhandled subscription view %T", view))
	}
}
