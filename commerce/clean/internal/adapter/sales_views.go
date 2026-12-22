package adapter

import (
	"fmt"
	"network/internal/application"
	"network/internal/domain"
)

func presentSales(view any, version int) string {
	switch v := view.(type) {
	case application.BuyerAccount:
		return row(v.Currency, v.Limit, v.Terms, v.Status, v.Exposure, v.PastDue, v.RealizedFX)
	case domain.Deal:
		return row(v.Buyer, v.SKU, v.Price, v.Units, v.Available, v.Expiry)
	case domain.Promotion:
		return row(v.SKU, v.Currency, v.Allowance, v.Rate, v.Remaining, v.Expiry)
	case domain.Offer:
		base := row(v.Buyer, v.SKU, v.Site, v.Units, v.Tariff, v.Deal, v.Promo, v.List, v.Discount, v.Tax, v.Gross)
		if version == 1 {
			return base
		}
		return row(base, v.RateID, v.Base, v.Expiry, v.Status)
	case domain.Sale:
		return row(v.Offer, v.Actor, v.Status, v.Picker, v.ShippedDay, v.DeliveredDay, v.Invoice)
	case domain.Receivable:
		return row(v.Sale, v.Buyer, v.Gross, v.Base, v.Due, v.PaidForeign, v.PaidBase, v.CashBase, v.Status)
	case domain.Deposit:
		return row(v.Buyer, v.Cashier, v.Amount, v.Unapplied)
	case domain.Allocation:
		return row(v.Invoice, v.Receipt, v.Foreign, v.Principal, v.Cash, v.RateID, v.Actor)
	case domain.TradeAging:
		return row(v.NotDue, v.Days1to30, v.Days31to60, v.Older)
	case domain.Collection:
		return row(v.Invoice, v.PromiseDay, v.PromisedPrincipal, v.Actor, v.Status)
	case domain.BuyerStatement:
		return row(v.Buyer, v.Day, v.Exposure, v.PastDue, v.RealizedFX, v.Unapplied)
	default:
		panic(fmt.Sprintf("unhandled sales view %T", view))
	}
}
