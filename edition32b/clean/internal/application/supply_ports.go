package application

import "network/internal/domain"

type StockObservation struct {
	Free, Capacity int
	Frozen         bool
}

type Inventory interface {
	Observe(site, sku string) (StockObservation, domain.Fault)
	Receive(id, site, sku string, units int) domain.Fault
}

type Payables interface {
	Payout(id string, amount int, actor string) domain.Fault
	Payment(id string) (domain.PaymentEvidence, domain.Fault)
}
