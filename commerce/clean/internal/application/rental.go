package application

import "network/internal/domain"

type RentalCommand struct {
	Command
	Key string
}

type RentalStock interface {
	Reserve(id, site, sku string, units int) domain.Fault
	Dispatch(id string) domain.Fault
}

type RentalCredit interface {
	Account(buyer string) (status string, pastDue int, fault domain.Fault)
}

type RentalFunds interface {
	Fund(booking string, amount int) domain.Fault
}

type RentalPeers interface {
	RentalStock
	RentalCredit
	RentalFunds
}

type Rental struct {
	Today     int
	Classes   map[string]*domain.AssetClass
	Assets    map[string]*domain.Asset
	Snapshots map[string]*domain.CapitalSnapshot
	Rates     map[string]*domain.RentalRate
	Renters   map[string]*domain.Renter
	Entries   map[string]domain.EscrowEntry
	Bookings  domain.RentalCalendar
	Payments  map[string]domain.RentalPayment
	Jobs      map[string]*domain.AssetRepair
}

func NewRental() *Rental {
	return &Rental{
		Today:     1,
		Classes:   make(map[string]*domain.AssetClass),
		Assets:    make(map[string]*domain.Asset),
		Snapshots: make(map[string]*domain.CapitalSnapshot),
		Rates:     make(map[string]*domain.RentalRate),
		Renters:   make(map[string]*domain.Renter),
		Entries:   make(map[string]domain.EscrowEntry),
		Bookings:  make(domain.RentalCalendar),
		Payments:  make(map[string]domain.RentalPayment),
		Jobs:      make(map[string]*domain.AssetRepair),
	}
}

func (r *Rental) Handle(c RentalCommand, p RentalPeers) Result {
	switch c.Op {
	case "advance":
		if c.Day <= r.Today || c.Day > domain.LastRentalDay {
			return outcome("stale")
		}
		r.Today = c.Day
		return Result{}
	case "class", "acquire", "reserve", "commission", "retire", "snapshot":
		return outcome(r.register(c.Command, p))
	case "renter", "insure", "deposit", "withdraw":
		return outcome(r.wallet(c.Command, p))
	case "rate", "book", "extend", "cancel":
		return outcome(r.plan(c))
	case "find":
		return r.find(c.Command)
	case "pickup", "return", "assess":
		return outcome(r.custody(c.Command, p))
	case "pay", "settle":
		return outcome(r.collect(c.Command, p))
	case "inspect", "work", "secure", "install", "certify":
		return outcome(r.maintain(c.Command, p))
	default:
		return r.report(c.Command)
	}
}
