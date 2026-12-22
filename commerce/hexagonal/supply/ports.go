package supply

import "network/application"

type Stock struct {
	Saleable, Reserved, Space int
	Frozen                    bool
}

type StockReader interface {
	Observe(site, sku string) (Stock, application.Status)
}

type Receiving interface {
	Receive(consignment, site, sku string, units int) application.Status
}

type Payment struct {
	Kind, Status, Originator string
	Gross                    int
}

type Treasury interface {
	Payout(invoice string, gross int, approver string) application.Status
	Payment(invoice string) (Payment, application.Status)
}
