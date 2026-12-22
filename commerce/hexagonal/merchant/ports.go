package merchant

import "network/application"

// These messages are owned by the merchant. Only outbound adapters know how
// another authority represents a receipt or a settlement.
type Parcel struct {
	Order, Site, SKU string
	Units            int
}
type Inspection struct {
	Parcel
	Decision, Inspector string
}

type Depot interface {
	Dock(id string, goods Parcel) application.Status
	Lookup(id string) (Inspection, application.Status)
}

type Carrier interface {
	Book(id, ref, site string, units int) application.Status
	Track(id string) application.Status
}

type Instruction struct {
	ID, Kind string
	Amount   int
}

type Bank interface {
	Send(Instruction) application.Status
	Reconcile(Instruction) application.Status
}
