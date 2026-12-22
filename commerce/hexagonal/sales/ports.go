package sales

import "network/application"

// Reservations are exclusive to this office. After an irreversible
// pick or recall decision only that same decision can be retried.
type Warehouse interface {
	Reserve(sale, site, sku string, units int) application.Status
	Cancel(sale string) application.Status
	Dispatch(sale string) application.Status
}

type Carrier interface {
	Book(sale, buyer, site string, units int) application.Status
	Track(sale string) application.Status
}

type Aftercare interface {
	Import(sale, sku string, units, gross, tax int) application.Status
}
