package depot

import "network/application"

type Entitlement struct {
	SKU       string
	Remaining int
}

type Entitlements interface {
	Entitlement(order string) (Entitlement, application.Status)
}

type Stockroom interface {
	Reserve(part, site, sku string, units int) application.Status
	Dispatch(part string) application.Status
}

type Courier interface {
	Book(ticket, device, site string) application.Status
	Track(ticket string) application.Status
}
