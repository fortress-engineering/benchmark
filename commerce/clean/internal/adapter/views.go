package adapter

import (
	"fmt"
	"strings"

	"network/internal/application"
	"network/internal/domain"
)

func row(values ...any) string {
	fields := make([]string, len(values))
	for i, v := range values {
		fields[i] = fmt.Sprint(v)
		if fields[i] == "" {
			fields[i] = "-"
		}
	}
	return strings.Join(fields, ":")
}

func present(view any, version int) string {
	switch v := view.(type) {
	case domain.StockAdjustment:
		return row(v.Site, v.SKU, v.Before, v.Reserved, v.After, v.Actor)
	case domain.Receipt:
		return row(v.Order, v.Site, v.SKU, v.Units, v.Status, v.Inspector)
	case domain.Reservation:
		return row(v.Site, v.SKU, v.Units, v.Status)
	case application.StockView:
		return row(v.Saleable, v.Reserved, v.Quarantine, v.Scrapped, v.Space, v.Status)
	case domain.Order:
		return row(v.SKU, v.Units, v.Units-v.Allocated, v.Amount, v.Tax)
	case domain.Return:
		base := row(v.Order, v.Site, v.Units, v.Gross, v.Tax, v.Status)
		if version == 1 {
			return base
		}
		return row(base, v.Disposition, v.Requester, v.Inspector, v.Approver)
	case domain.Shipment:
		return row(v.ReturnID, v.Actor, v.Status)
	case domain.Transfer:
		base := row(v.Kind, v.ReturnID, v.Amount, v.Tax, v.Status)
		if version == 1 {
			return base
		}
		return row(base, v.Originator, v.Approver, v.Posted, v.Reversed)
	case domain.Ledger:
		return row(v.Cash, v.Reserved, v.Available(), v.PostedGross, v.PostedTax, v.Period)
	case domain.Line:
		return row(v.TransferID, v.Amount, v.Status, v.Uploader, v.Resolver, v.Correction, v.Period)
	case domain.Amendment:
		return row(v.TransferID, v.OriginalPeriod, v.Amount, v.Actor, v.BookingPeriod)
	case domain.Book:
		base := row(v.PostedGross, v.PostedTax, v.Cash, v.Reserved)
		if version == 1 {
			return base
		}
		return row(base, v.Amendments)
	default:
		panic(fmt.Sprintf("unhandled view %T", view))
	}
}
