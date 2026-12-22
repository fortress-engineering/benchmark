package assurance

import "network/application"

type Production struct {
	SKU, Status             string
	Consumed, Good, Stocked int
}

type Traceability interface {
	Trace(lot string) (map[string]Production, application.Status)
}

type Bulletin struct {
	SKU, Site string
	Active    bool
	End       int
}

type Device struct {
	Owner, Sale string // Sale is empty for orders outside the sales network.
	Active      bool
}

type Repair struct {
	Device, Owner, Site, Bulletin string
	Closed                        bool
	CloseDay                      int
}

type Service interface {
	Bulletin(key string) (Bulletin, application.Status)
	Device(serial string) (Device, application.Status)
	Repair(ticket string) (Repair, application.Status)
}

type Sale struct {
	Offer    string
	Exported bool
}

type Sales interface {
	Progress(sale string) (Sale, application.Status)
	OfferSKU(offer string) (string, application.Status)
}

// Reservations and payouts acknowledge the same immutable intent on retry.
type Reservations interface {
	Reserve(hold, site, sku string, units int) application.Status
	Cancel(hold string) application.Status
	Dispatch(hold string) application.Status
}

type Payment struct {
	Kind, Originator string
	Settled          bool
	Amount, Period   int
}

type Treasury interface {
	Payout(grant, approver string, amount int) application.Status
	Payment(grant string) (Payment, application.Status)
}
