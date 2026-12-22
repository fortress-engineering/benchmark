package rental

import "network/application"

type Account struct {
	Active  bool
	PastDue int
}
type CreditOffice interface {
	Account(buyer string) (Account, application.Status)
}

// The adapter must acknowledge retries of the same physical withdrawal.
type Equipment interface {
	HoldAsset(serial, site, sku string) application.Status
	IssueAsset(serial string) application.Status
}

type Parts interface {
	HoldParts(job, site, sku string, units int) application.Status
	IssueParts(job string) application.Status
}

type Treasury interface {
	Fund(booking string, amount int) application.Status
}
