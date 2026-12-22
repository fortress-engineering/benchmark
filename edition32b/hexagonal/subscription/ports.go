package subscription

import "network/application"

type Device struct {
	Order, Owner string
	Active       bool
}

type Devices interface {
	Device(serial string) (Device, application.Status)
}

type Entitlement struct {
	SKU       string
	Remaining int
}

type Orders interface {
	Entitlement(order string) (Entitlement, application.Status)
}

// Receipts acknowledges a single cash effect per invoice across retries.
type Receipts interface {
	Fund(invoice string, amount int) application.Status
}
